package seeds

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/forkorigin/forkorigin/internal/forge"
	"gopkg.in/yaml.v3"
)

// ErrRepoNotFound is returned by EnrichRepo when GitHub replies 404 (the repo
// was deleted, made private, or renamed away).
var ErrRepoNotFound = errors.New("repo not found")

// githubSearchResultCap is the maximum number of results the GitHub Search
// API will return for any single query. Requesting results beyond this cap
// (e.g. page 11 at per_page=100) returns HTTP 422.
const githubSearchResultCap = 1000

type Source struct {
	Type   string   `yaml:"type"`
	Query  string   `yaml:"query"`
	Limit  int      `yaml:"limit"`
	Repos  []string `yaml:"repos"`
}

type Config struct {
	Sources []Source `yaml:"sources"`
}

type Expander struct {
	githubToken string
	client      *http.Client
}

func NewExpander(githubToken string) *Expander {
	return &Expander{
		githubToken: githubToken,
		client:      &http.Client{Timeout: 30 * time.Second},
	}
}

func LoadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, err
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func (e *Expander) logf(format string, args ...any) {
	log.Printf("seeds: "+format, args...)
}

func (e *Expander) Expand(ctx context.Context, cfg Config) ([]forge.Repo, error) {
	seen := map[string]struct{}{}
	var repos []forge.Repo

	for _, src := range cfg.Sources {
		var batch []forge.Repo
		var err error
		switch src.Type {
		case "static":
			batch, err = e.expandStatic(src)
		case "github_search", "github_topic":
			batch, err = e.expandGitHubSearch(ctx, src)
		default:
			continue
		}
		if err != nil {
			// A single failing source must not discard repos already
			// collected from earlier sources. Log and continue.
			e.logf("expand source %s failed: %v", src.Type, err)
			continue
		}
		for _, r := range batch {
			key := r.Forge + "/" + r.Owner + "/" + r.Name
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			repos = append(repos, r)
		}
	}
	return repos, nil
}

func (e *Expander) expandStatic(src Source) ([]forge.Repo, error) {
	var repos []forge.Repo
	for _, ref := range src.Repos {
		r, err := forge.ParseRef(ref)
		if err != nil {
			return nil, err
		}
		repos = append(repos, r)
	}
	return repos, nil
}

type ghSearchItem struct {
	FullName        string `json:"full_name"`
	CloneURL        string `json:"clone_url"`
	HTMLURL         string `json:"html_url"`
	DefaultRef      string `json:"default_branch"`
	StargazersCount int    `json:"stargazers_count"`
	CreatedAt       string `json:"created_at"`
}

type ghSearchResponse struct {
	Items []ghSearchItem `json:"items"`
}

// searchPage fetches a single page of repository search results. capped is
// true when GitHub reports the 1000-result cap was reached (HTTP 422), which
// callers treat as a clean end-of-results rather than an error.
func (e *Expander) searchPage(ctx context.Context, query, sort, order string, perPage, page int) (items []ghSearchItem, capped bool, err error) {
	reqURL := fmt.Sprintf("https://api.github.com/search/repositories?q=%s&sort=%s&order=%s&per_page=%d&page=%d",
		strings.ReplaceAll(query, " ", "+"), sort, order, perPage, page)

	// The Search API allows ~30 requests/minute. Rather than pace from the
	// outside, we burst to the limit and, when GitHub says the budget is spent
	// (403/429, or X-RateLimit-Remaining: 0), wait until the window resets and
	// retry. This keeps discovery at the API ceiling without tripping it.
	const maxAttempts = 8
	for attempt := 1; ; attempt++ {
		req, rerr := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
		if rerr != nil {
			return nil, false, rerr
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		if e.githubToken != "" {
			req.Header.Set("Authorization", "Bearer "+e.githubToken)
		}

		resp, derr := e.client.Do(req)
		if derr != nil {
			return nil, false, derr
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		switch {
		case resp.StatusCode == http.StatusUnprocessableEntity:
			return nil, true, nil
		case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests:
			// Primary (per-minute) or secondary rate limit hit. Wait and retry.
			if attempt >= maxAttempts {
				return nil, false, fmt.Errorf("github search rate limited after %d attempts: %s", attempt, strings.TrimSpace(string(body)))
			}
			wait := rateLimitWait(resp.Header)
			e.logf("search rate limited (status %d); waiting %s before retry", resp.StatusCode, wait)
			if serr := sleepCtx(ctx, wait); serr != nil {
				return nil, false, serr
			}
			continue
		case resp.StatusCode != http.StatusOK:
			return nil, false, fmt.Errorf("github api %d: %s", resp.StatusCode, string(body))
		}

		var result ghSearchResponse
		if jerr := json.Unmarshal(body, &result); jerr != nil {
			return nil, false, jerr
		}

		// Proactively pause when this response spent the last of the budget, so
		// the next call doesn't immediately 403.
		if resp.Header.Get("X-RateLimit-Remaining") == "0" {
			if wait := untilReset(resp.Header); wait > 0 {
				_ = sleepCtx(ctx, wait)
			}
		}
		return result.Items, false, nil
	}
}

// rateLimitWait decides how long to pause after a rate-limited response.
func rateLimitWait(h http.Header) time.Duration {
	// Retry-After (seconds) is sent for secondary rate limits; honor it first.
	if ra := strings.TrimSpace(h.Get("Retry-After")); ra != "" {
		if secs, err := strconv.Atoi(ra); err == nil && secs >= 0 {
			return clampWait(time.Duration(secs) * time.Second)
		}
	}
	if d := untilReset(h); d > 0 {
		return clampWait(d)
	}
	return 60 * time.Second
}

// untilReset returns how long until the X-RateLimit-Reset epoch, or 0.
func untilReset(h http.Header) time.Duration {
	reset := strings.TrimSpace(h.Get("X-RateLimit-Reset"))
	if reset == "" {
		return 0
	}
	secs, err := strconv.ParseInt(reset, 10, 64)
	if err != nil {
		return 0
	}
	d := time.Until(time.Unix(secs, 0))
	if d < 0 {
		return 0
	}
	return d + time.Second // small cushion past the reset
}

func clampWait(d time.Duration) time.Duration {
	switch {
	case d < time.Second:
		return time.Second
	case d > 2*time.Minute:
		return 2 * time.Minute
	default:
		return d
	}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// repoFromItem converts a search result into a forge.Repo, reporting false for
// malformed entries that should be skipped.
func repoFromItem(item ghSearchItem) (forge.Repo, bool) {
	parts := strings.SplitN(item.FullName, "/", 2)
	if len(parts) != 2 {
		return forge.Repo{}, false
	}
	repo := forge.Repo{
		Forge:         "github",
		Owner:         parts[0],
		Name:          parts[1],
		CloneURL:      item.CloneURL,
		WebURL:        item.HTMLURL,
		CommitURLBase: item.HTMLURL + "/commit/",
	}
	if item.StargazersCount > 0 {
		stars := item.StargazersCount
		repo.Stars = &stars
	}
	return repo, true
}

func (e *Expander) expandGitHubSearch(ctx context.Context, src Source) ([]forge.Repo, error) {
	query := src.Query
	if src.Type == "github_topic" && !strings.Contains(query, "topic:") {
		query = "topic:" + strings.TrimPrefix(query, "topic:")
	}
	limit := src.Limit
	if limit <= 0 {
		limit = 30
	}
	// The GitHub Search API only exposes the first 1000 results for a query;
	// asking for more returns HTTP 422. Cap the request so we stop cleanly.
	if limit > githubSearchResultCap {
		limit = githubSearchResultCap
	}

	var repos []forge.Repo
	perPage := 100
	if limit < perPage {
		perPage = limit
	}

	for page := 1; len(repos) < limit; page++ {
		// Don't request a page that would reach past the API's result cap.
		if (page-1)*perPage >= githubSearchResultCap {
			break
		}
		items, capped, err := e.searchPage(ctx, query, "stars", "desc", perPage, page)
		if err != nil {
			return nil, err
		}
		if capped {
			e.logf("github search result cap reached for %q, returning %d repos", query, len(repos))
			break
		}
		if len(items) == 0 {
			break
		}
		for _, item := range items {
			repo, ok := repoFromItem(item)
			if !ok {
				continue
			}
			repos = append(repos, repo)
			if len(repos) >= limit {
				return repos, nil
			}
		}
	}
	return repos, nil
}

// discoverEpoch is a date safely before any GitHub repository was created.
// When the crawl window reaches past it, the walk wraps back to the present.
const discoverEpoch = "2007-10-01"

const dateLayout = "2006-01-02"

// Discover pulls one window of repositories, walking backward through time by
// `created:` date ranges so it can collect far more than GitHub Search's
// 1000-result-per-query cap over successive calls. GitHub's repository search
// does not support sorting by creation date, so coverage comes from narrow
// date windows rather than an ordered scan.
//
// cursor is the ISO date (YYYY-MM-DD) marking the newer edge of the next
// window; an empty cursor starts from today. windowDays is the window width.
// It returns the repos found in this window plus the cursor to pass next time.
// When the walk reaches repositories older than discoverEpoch it wraps back to
// today, so the following pass picks up repos created since the crawl began.
// baseQuery is a filter such as "stars:>100".
func (e *Expander) Discover(ctx context.Context, baseQuery, cursor string, windowDays int) (repos []forge.Repo, nextCursor string, err error) {
	base := strings.TrimSpace(baseQuery)
	if base == "" {
		base = "stars:>100"
	}
	if windowDays < 1 {
		windowDays = 7
	}

	before := cursor
	if before == "" {
		before = time.Now().UTC().Format(dateLayout)
	}
	beforeT, perr := time.Parse(dateLayout, before)
	if perr != nil {
		beforeT = time.Now().UTC()
		before = beforeT.Format(dateLayout)
	}

	epochT, _ := time.Parse(dateLayout, discoverEpoch)
	if !beforeT.After(epochT) {
		// Already past the start of history; wrap to the present.
		return nil, "", nil
	}

	// Shrink the window if it holds more repos than the API will return, so a
	// dense date range doesn't silently drop repositories.
	win := windowDays
	for {
		start := beforeT.AddDate(0, 0, -(win - 1))
		if start.Before(epochT) {
			start = epochT
		}
		query := fmt.Sprintf("%s created:%s..%s", base, start.Format(dateLayout), before)

		found, capped, qerr := e.collectWindow(ctx, query)
		if qerr != nil {
			return nil, before, qerr
		}
		if capped && win > 1 {
			if win > 2 {
				win /= 2
			} else {
				win = 1
			}
			continue
		}
		if capped {
			e.logf("discovery window ending %s holds >%d repos; some skipped", before, githubSearchResultCap)
		}

		next := start.AddDate(0, 0, -1)
		if !next.After(epochT) {
			nextCursor = "" // wrap back to the present
		} else {
			nextCursor = next.Format(dateLayout)
		}
		return found, nextCursor, nil
	}
}

// collectWindow fetches every page of a search query up to the API's result
// cap. capped is true when the cap was reached, meaning the query matched more
// repos than could be returned.
func (e *Expander) collectWindow(ctx context.Context, query string) (repos []forge.Repo, capped bool, err error) {
	const perPage = 100
	for page := 1; ; page++ {
		if (page-1)*perPage >= githubSearchResultCap {
			return repos, true, nil
		}
		items, hitCap, err := e.searchPage(ctx, query, "stars", "desc", perPage, page)
		if err != nil {
			return nil, false, err
		}
		if hitCap {
			return repos, true, nil
		}
		if len(items) == 0 {
			return repos, false, nil
		}
		for _, item := range items {
			if repo, ok := repoFromItem(item); ok {
				repos = append(repos, repo)
			}
		}
		if len(items) < perPage {
			return repos, false, nil
		}
	}
}

func (e *Expander) EnrichRepo(ctx context.Context, r forge.Repo) (forge.Repo, string, error) {
	if r.Forge != "github" {
		return r, "main", nil
	}
	url := fmt.Sprintf("https://api.github.com/repos/%s/%s", r.Owner, r.Name)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return r, "main", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	if e.githubToken != "" {
		req.Header.Set("Authorization", "Bearer "+e.githubToken)
	}

	resp, err := e.client.Do(req)
	if err != nil {
		return r, "main", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		// Deleted, renamed, or private now. Report it so callers can retire the
		// repo from backfill work instead of retrying it forever.
		return r, "main", ErrRepoNotFound
	}
	if resp.StatusCode != http.StatusOK {
		// Transient (rate limit, 5xx): leave the repo untouched to retry later.
		return r, "main", nil
	}
	var info struct {
		CloneURL        string `json:"clone_url"`
		DefaultBranch   string `json:"default_branch"`
		HTMLURL         string `json:"html_url"`
		StargazersCount int    `json:"stargazers_count"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
		return r, "main", err
	}
	if info.CloneURL != "" {
		r.CloneURL = info.CloneURL
	}
	if info.HTMLURL != "" {
		r.WebURL = info.HTMLURL
		r.CommitURLBase = info.HTMLURL + "/commit/"
	}
	if info.StargazersCount >= 0 {
		stars := info.StargazersCount
		r.Stars = &stars
	}
	branch := info.DefaultBranch
	if branch == "" {
		branch = "main"
	}
	return r, branch, nil
}
