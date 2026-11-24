package seeds

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

// stubTransport serves canned search responses based on the width of the
// `created:START..END` range in the request query.
type stubTransport struct {
	// capWiderThanDays: windows wider than this many days report the API's
	// 1000-result cap (HTTP 422). 0 disables the cap.
	capWiderThanDays int
	// itemsPerWindow is how many repos a non-capped window returns.
	itemsPerWindow int
	calls          int
}

func (s *stubTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	s.calls++
	q := req.URL.Query().Get("q")
	start, end := parseCreatedRange(q)

	if s.capWiderThanDays > 0 && !start.IsZero() && !end.IsZero() {
		if int(end.Sub(start).Hours()/24)+1 > s.capWiderThanDays {
			return jsonResponse(http.StatusUnprocessableEntity, `{"message":"Only the first 1000 search results are available"}`), nil
		}
	}

	var items []string
	for i := 0; i < s.itemsPerWindow; i++ {
		items = append(items, fmt.Sprintf(
			`{"full_name":"owner%d/repo%d","clone_url":"https://github.com/owner%d/repo%d.git","html_url":"https://github.com/owner%d/repo%d","default_branch":"main","stargazers_count":%d}`,
			i, i, i, i, i, i, 100+i))
	}
	page := req.URL.Query().Get("page")
	// Only page 1 has items; later pages are empty so pagination terminates.
	if page != "" && page != "1" {
		items = nil
	}
	body := fmt.Sprintf(`{"items":[%s]}`, strings.Join(items, ","))
	return jsonResponse(http.StatusOK, body), nil
}

func parseCreatedRange(q string) (start, end time.Time) {
	// url.Query() decodes "+" to spaces, so split on both. The created
	// qualifier looks like created:START..END
	for _, tok := range strings.FieldsFunc(q, func(r rune) bool { return r == ' ' || r == '+' }) {
		if !strings.HasPrefix(tok, "created:") {
			continue
		}
		rng := strings.TrimPrefix(tok, "created:")
		parts := strings.SplitN(rng, "..", 2)
		if len(parts) != 2 {
			return
		}
		start, _ = time.Parse(dateLayout, parts[0])
		end, _ = time.Parse(dateLayout, parts[1])
		return
	}
	return
}

func jsonResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     http.Header{"Content-Type": []string{"application/json"}},
	}
}

func newStubExpander(t *stubTransport) *Expander {
	return &Expander{client: &http.Client{Transport: t}}
}

func TestDiscoverAdvancesCursorBackward(t *testing.T) {
	e := newStubExpander(&stubTransport{itemsPerWindow: 3})

	repos, next, err := e.Discover(context.Background(), "stars:>100", "2020-06-30", 7)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(repos) != 3 {
		t.Fatalf("got %d repos, want 3", len(repos))
	}
	// Window is 2020-06-24..2020-06-30, so the next window ends the day before.
	if next != "2020-06-23" {
		t.Fatalf("next cursor = %q, want 2020-06-23", next)
	}
}

func TestDiscoverWrapsAtEpoch(t *testing.T) {
	e := newStubExpander(&stubTransport{itemsPerWindow: 0})

	// A cursor just after the epoch clamps the window to the epoch and wraps.
	_, next, err := e.Discover(context.Background(), "stars:>100", "2007-10-04", 7)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if next != "" {
		t.Fatalf("next cursor = %q, want empty (wrap)", next)
	}
}

func TestDiscoverCursorBeforeEpochWraps(t *testing.T) {
	e := newStubExpander(&stubTransport{itemsPerWindow: 0})

	repos, next, err := e.Discover(context.Background(), "stars:>100", "2001-01-01", 7)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if next != "" || repos != nil {
		t.Fatalf("got repos=%v next=%q, want nil/empty wrap", repos, next)
	}
}

func TestDiscoverShrinksWindowOnCap(t *testing.T) {
	// Windows wider than 2 days report the cap, forcing a shrink from 8 -> 4 -> 2.
	stub := &stubTransport{capWiderThanDays: 2, itemsPerWindow: 2}
	e := newStubExpander(stub)

	repos, next, err := e.Discover(context.Background(), "stars:>100", "2020-06-30", 8)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(repos) != 2 {
		t.Fatalf("got %d repos, want 2 after shrink", len(repos))
	}
	// Final accepted window is 2 days (2020-06-29..2020-06-30); next ends 06-28.
	if next != "2020-06-28" {
		t.Fatalf("next cursor = %q, want 2020-06-28", next)
	}
}

func TestDiscoverEmptyCursorStartsFromToday(t *testing.T) {
	stub := &stubTransport{itemsPerWindow: 1}
	e := newStubExpander(stub)

	_, _, err := e.Discover(context.Background(), "stars:>100", "", 7)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if stub.calls == 0 {
		t.Fatal("expected at least one search request")
	}
}

func TestExpandContinuesWhenSourceFails(t *testing.T) {
	// github_search hits a 500; static seeds must still come through.
	stub5xx := &errorTransport{status: http.StatusInternalServerError}
	e := &Expander{client: &http.Client{Transport: stub5xx}}

	cfg := Config{Sources: []Source{
		{Type: "static", Repos: []string{"github.com/golang/go"}},
		{Type: "github_search", Query: "stars:>1000", Limit: 10},
	}}

	repos, err := e.Expand(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Expand should not error on a single failing source: %v", err)
	}
	if len(repos) != 1 || repos[0].Owner != "golang" || repos[0].Name != "go" {
		t.Fatalf("expected the static repo to survive, got %+v", repos)
	}
}

type errorTransport struct{ status int }

func (e *errorTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// Only the search endpoint should 5xx; anything else is unexpected here.
	if !strings.Contains(req.URL.Path, "/search/") {
		return jsonResponse(http.StatusOK, `{}`), nil
	}
	return jsonResponse(e.status, `{"message":"boom"}`), nil
}
