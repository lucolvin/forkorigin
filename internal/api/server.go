package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/forkorigin/forkorigin/internal/forge"
	"github.com/forkorigin/forkorigin/internal/license"
	"github.com/forkorigin/forkorigin/internal/search"
	"github.com/forkorigin/forkorigin/internal/store"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// rawClient fetches license blobs from GitHub's raw CDN to render diffs for
// events scanned before license text was stored. Public content only; no token.
var rawClient = &http.Client{Timeout: 5 * time.Second}

// diffHasChanges reports whether a diff contains at least one added or removed
// line (as opposed to only context lines).
func diffHasChanges(lines []license.DiffLine) bool {
	for _, l := range lines {
		if l.Op != " " {
			return true
		}
	}
	return false
}

// fetchRawLicense returns the text of a license file at a specific commit.
func fetchRawLicense(ctx context.Context, fr forge.Repo, sha, path string) (string, error) {
	if fr.Forge != "github" {
		return "", fmt.Errorf("unsupported forge %q", fr.Forge)
	}
	url := fmt.Sprintf("https://raw.githubusercontent.com/%s/%s/%s/%s", fr.Owner, fr.Name, sha, path)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := rawClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("raw status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if err != nil {
		return "", err
	}
	return string(body), nil
}

type Server struct {
	search *search.Service
	store  *store.Store
	log    *slog.Logger
}

func NewServer(st *store.Store, log *slog.Logger) *Server {
	return &Server{
		search: search.New(st),
		store:  st,
		log:    log,
	}
}

func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Logger)
	r.Use(corsMiddleware)

	r.Get("/health", s.health)
	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/repos", s.listRepos)
		r.Get("/repos/{forge}/{owner}/{name}", s.getRepo)
		r.Get("/repos/{forge}/{owner}/{name}/timeline", s.getTimeline)
		r.Get("/stats", s.getStats)
		r.Get("/metrics", s.getMetrics)
		r.Get("/recent", s.getRecent)
	})
	return r
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) listRepos(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	params := store.SearchParams{
		Query: r.URL.Query().Get("q"),
		SPDX:  r.URL.Query().Get("spdx"),
		Forge: r.URL.Query().Get("forge"),
		Page:  page,
		Limit: 20,
	}
	repos, total, err := s.search.SearchRepos(r.Context(), params)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	for i := range repos {
		normalizeRepoLicense(&repos[i])
	}
	if repos == nil {
		repos = []store.Repo{}
	}
	if page < 1 {
		page = 1
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"repos": repos,
		"total": total,
		"page":  page,
		"limit": params.Limit,
	})
}

func (s *Server) getRepo(w http.ResponseWriter, r *http.Request) {
	forgeName := chi.URLParam(r, "forge")
	owner := chi.URLParam(r, "owner")
	name := chi.URLParam(r, "name")

	repo, err := s.search.GetRepo(r.Context(), forgeName, owner, name)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}

	fr := webURLForRepo(repo)
	normalizeRepoLicense(&repo)
	writeJSON(w, http.StatusOK, map[string]any{
		"repo":    repo,
		"web_url": fr.WebURL,
		"slug":    forge.Slug(fr),
	})
}

func (s *Server) getTimeline(w http.ResponseWriter, r *http.Request) {
	forgeName := chi.URLParam(r, "forge")
	owner := chi.URLParam(r, "owner")
	name := chi.URLParam(r, "name")

	repo, err := s.store.GetRepo(r.Context(), forgeName, owner, name)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}

	events, err := s.store.ListTimeline(r.Context(), repo.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}

	fr := webURLForRepo(repo)

	// Resolve license bodies to diff consecutive versions. Prefer the stored
	// (deduped) text; for events scanned before text was kept, best-effort fetch
	// from the raw CDN and cache it, bounded so a timeline view stays snappy.
	hashes := make([]string, 0, len(events))
	for _, e := range events {
		hashes = append(hashes, e.ContentSHA256)
	}
	bodies, err := s.store.GetLicenseContents(r.Context(), hashes)
	if err != nil {
		bodies = map[string]string{}
	}
	fetchBudget := 8
	resolveBody := func(e store.LicenseEvent) string {
		if b, ok := bodies[e.ContentSHA256]; ok {
			return b
		}
		if fetchBudget <= 0 {
			return ""
		}
		fetchBudget--
		b, ferr := fetchRawLicense(r.Context(), fr, e.CommitSHA, e.LicensePath)
		if ferr != nil {
			return ""
		}
		bodies[e.ContentSHA256] = b
		_ = s.store.UpsertLicenseContent(r.Context(), e.ContentSHA256, b)
		return b
	}

	// Events are newest-first. Diff each event against the next older event on
	// the same license path (the scanner only records content changes, so every
	// adjacent same-path pair genuinely differs).
	diffByIndex := map[int][]license.DiffLine{}
	newerIdxByPath := map[string]int{}
	for i, e := range events {
		if prev, ok := newerIdxByPath[e.LicensePath]; ok {
			newer := events[prev]
			if newer.ContentSHA256 != e.ContentSHA256 {
				nb := resolveBody(newer)
				ob := resolveBody(e)
				if nb != "" && ob != "" {
					dl := license.DiffLines(ob, nb)
					// Only keep diffs with real line changes; a hash can differ
					// on whitespace/line-endings alone, which is just noise.
					if diffHasChanges(dl) {
						diffByIndex[prev] = dl
					}
				}
			}
		}
		newerIdxByPath[e.LicensePath] = i
	}

	type eventView struct {
		store.LicenseEvent
		CommitURL string             `json:"commit_url"`
		FileURL   string             `json:"file_url"`
		Diff      []license.DiffLine `json:"diff,omitempty"`
	}
	views := make([]eventView, 0, len(events))
	for i, e := range events {
		e.SPDXID, e.MatchedLicense = license.NormalizeSPDX(e.SPDXID, e.MatchedLicense)
		views = append(views, eventView{
			LicenseEvent: e,
			CommitURL:    forge.CommitURL(fr, e.CommitSHA),
			FileURL:      forge.FileURL(fr, e.CommitSHA, e.LicensePath),
			Diff:         diffByIndex[i],
		})
	}

	availability, err := s.store.ListAvailabilityEvents(r.Context(), repo.ID)
	if err != nil {
		availability = []store.AvailabilityEvent{}
	}

	normalizeRepoLicense(&repo)
	writeJSON(w, http.StatusOK, map[string]any{
		"repo":         repo,
		"events":       views,
		"availability": availability,
	})
}

func (s *Server) getStats(w http.ResponseWriter, r *http.Request) {
	stats, err := s.search.Stats(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}

func (s *Server) getMetrics(w http.ResponseWriter, r *http.Request) {
	m, err := s.store.GetMetrics(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) getRecent(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 {
		limit = 20
	}
	events, repos, total, err := s.search.RecentChanges(r.Context(), page, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if page < 1 {
		page = 1
	}

	type item struct {
		Event store.LicenseEvent `json:"event"`
		Repo  store.Repo         `json:"repo"`
	}
	items := make([]item, 0, len(events))
	for i, e := range events {
		if i < len(repos) {
			e.SPDXID, e.MatchedLicense = license.NormalizeSPDX(e.SPDXID, e.MatchedLicense)
			normalizeRepoLicense(&repos[i])
			items = append(items, item{Event: e, Repo: repos[i]})
		}
	}
	if items == nil {
		items = []item{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
		"total": total,
		"page":  page,
		"limit": limit,
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Accept")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func webURLForRepo(repo store.Repo) forge.Repo {
	switch repo.Forge {
	case "gitlab":
		base := "https://gitlab.com/" + repo.Owner + "/" + repo.Name
		return forge.Repo{
			Forge: repo.Forge, Owner: repo.Owner, Name: repo.Name,
			WebURL: base, CommitURLBase: base + "/-/commit/",
		}
	default:
		base := "https://github.com/" + repo.Owner + "/" + repo.Name
		return forge.Repo{
			Forge: repo.Forge, Owner: repo.Owner, Name: repo.Name,
			WebURL: base, CommitURLBase: base + "/commit/",
		}
	}
}

func normalizeRepoLicense(repo *store.Repo) {
	repo.CurrentSPDX, repo.CurrentLicense = license.NormalizeSPDX(repo.CurrentSPDX, repo.CurrentLicense)
}
