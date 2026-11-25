package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/forkorigin/forkorigin/internal/forge"
	"github.com/forkorigin/forkorigin/internal/license"
	"github.com/forkorigin/forkorigin/internal/search"
	"github.com/forkorigin/forkorigin/internal/store"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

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

	type eventView struct {
		store.LicenseEvent
		CommitURL string `json:"commit_url"`
		FileURL   string `json:"file_url"`
	}
	views := make([]eventView, 0, len(events))
	for _, e := range events {
		e.SPDXID, e.MatchedLicense = license.NormalizeSPDX(e.SPDXID, e.MatchedLicense)
		views = append(views, eventView{
			LicenseEvent: e,
			CommitURL:    forge.CommitURL(fr, e.CommitSHA),
			FileURL:      forge.FileURL(fr, e.CommitSHA, e.LicensePath),
		})
	}

	normalizeRepoLicense(&repo)
	writeJSON(w, http.StatusOK, map[string]any{
		"repo":   repo,
		"events": views,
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
