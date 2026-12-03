package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repo struct {
	ID             uuid.UUID  `json:"id"`
	Forge          string     `json:"forge"`
	Owner          string     `json:"owner"`
	Name           string     `json:"name"`
	CloneURL       string     `json:"clone_url"`
	DefaultBranch  string     `json:"default_branch"`
	LastScannedAt  *time.Time `json:"last_scanned_at,omitempty"`
	ScanStatus     string     `json:"scan_status"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	CurrentSPDX    string     `json:"current_spdx,omitempty"`
	CurrentLicense string     `json:"current_license,omitempty"`
	Stars          *int       `json:"stars,omitempty"`
	// RemovedAt is set when the repo is no longer reachable on its forge
	// (deleted, renamed, or made private). Nil means currently reachable.
	RemovedAt *time.Time `json:"removed_at,omitempty"`
}

// AvailabilityEvent is one entry in a repo's immutable reachability history:
// it went dark ("removed") or came back ("restored").
type AvailabilityEvent struct {
	ID         uuid.UUID `json:"id"`
	RepoID     uuid.UUID `json:"repo_id"`
	Status     string    `json:"status"`
	Detail     string    `json:"detail"`
	ObservedAt time.Time `json:"observed_at"`
}

type LicenseEvent struct {
	ID             uuid.UUID `json:"id"`
	RepoID         uuid.UUID `json:"repo_id"`
	CommitSHA      string    `json:"commit_sha"`
	CommittedAt    time.Time `json:"committed_at"`
	AuthorName     string    `json:"author_name"`
	LicensePath    string    `json:"license_path"`
	ContentSHA256  string    `json:"content_sha256"`
	SPDXID         string    `json:"spdx_id"`
	Confidence     float32   `json:"confidence"`
	MatchedLicense string    `json:"matched_license"`
	IsRename       bool      `json:"is_rename"`
}

type ScanRun struct {
	ID         uuid.UUID  `json:"id"`
	RepoID     uuid.UUID  `json:"repo_id"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	Status     string     `json:"status"`
	Error      *string    `json:"error,omitempty"`
}

type Stats struct {
	RepoCount         int `json:"repo_count"`
	LicenseEventCount int `json:"license_event_count"`
	RecentChanges     int `json:"recent_changes"`
}

// LicenseCount is one bar in the license-distribution chart.
type LicenseCount struct {
	SPDX  string `json:"spdx"`
	Count int    `json:"count"`
}

// MonthCount is one column in the transitions-over-time chart (month = YYYY-MM).
type MonthCount struct {
	Month string `json:"month"`
	Count int    `json:"count"`
}

// Metrics backs the /stats page: headline counts plus data for the charts.
type Metrics struct {
	RepoCount          int            `json:"repo_count"`
	ScannedCount       int            `json:"scanned_count"`
	LicenseEventCount  int            `json:"license_event_count"`
	TransitionCount    int            `json:"transition_count"`
	TopLicenses        []LicenseCount `json:"top_licenses"`
	TransitionsByMonth []MonthCount   `json:"transitions_by_month"`
}

type Store struct {
	pool *pgxpool.Pool
}

func New(ctx context.Context, databaseURL string) (*Store, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("connect db: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("ping db: %w", err)
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() {
	s.pool.Close()
}

func (s *Store) UpsertRepo(ctx context.Context, forge, owner, name, cloneURL, defaultBranch string, stars *int) (Repo, error) {
	var starsArg sql.NullInt32
	if stars != nil {
		starsArg = sql.NullInt32{Int32: int32(*stars), Valid: true}
	}
	const q = `
		INSERT INTO repos (forge, owner, name, clone_url, default_branch, stars)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (forge, owner, name) DO UPDATE SET
			clone_url = EXCLUDED.clone_url,
			default_branch = EXCLUDED.default_branch,
			stars = COALESCE(EXCLUDED.stars, repos.stars),
			updated_at = NOW()
		RETURNING id, forge, owner, name, clone_url, default_branch, last_scanned_at, scan_status, stars, created_at, updated_at
	`
	var r Repo
	var starsCol sql.NullInt32
	err := s.pool.QueryRow(ctx, q, forge, owner, name, cloneURL, defaultBranch, starsArg).Scan(
		&r.ID, &r.Forge, &r.Owner, &r.Name, &r.CloneURL, &r.DefaultBranch,
		&r.LastScannedAt, &r.ScanStatus, &starsCol, &r.CreatedAt, &r.UpdatedAt,
	)
	r.Stars = intPtrFromNull(starsCol)
	return r, err
}

func (s *Store) GetRepo(ctx context.Context, forge, owner, name string) (Repo, error) {
	const q = `
		SELECT r.id, r.forge, r.owner, r.name, r.clone_url, r.default_branch,
		       r.last_scanned_at, r.scan_status, r.stars, r.created_at, r.updated_at,
		       r.removed_at,
		       COALESCE(le.spdx_id, ''), COALESCE(le.matched_license, '')
		FROM repos r
		LEFT JOIN LATERAL (
			SELECT spdx_id, matched_license
			FROM license_events
			WHERE repo_id = r.id
			ORDER BY committed_at DESC
			LIMIT 1
		) le ON true
		WHERE r.forge = $1 AND r.owner = $2 AND r.name = $3
	`
	var r Repo
	var starsCol sql.NullInt32
	err := s.pool.QueryRow(ctx, q, forge, owner, name).Scan(
		&r.ID, &r.Forge, &r.Owner, &r.Name, &r.CloneURL, &r.DefaultBranch,
		&r.LastScannedAt, &r.ScanStatus, &starsCol, &r.CreatedAt, &r.UpdatedAt,
		&r.RemovedAt,
		&r.CurrentSPDX, &r.CurrentLicense,
	)
	r.Stars = intPtrFromNull(starsCol)
	return r, err
}

func (s *Store) UpdateRepoScanStatus(ctx context.Context, repoID uuid.UUID, status string, scannedAt time.Time) error {
	const q = `UPDATE repos SET scan_status = $2, last_scanned_at = $3, updated_at = NOW() WHERE id = $1`
	_, err := s.pool.Exec(ctx, q, repoID, status, scannedAt)
	return err
}

// MarkRepoRemoved records that a repo is no longer reachable on its forge
// (a clone 404 — deleted, renamed, or made private; they are indistinguishable)
// and takes it out of the scan rotation. It advances last_scanned_at so the
// slow recheck sweep paces itself, and logs an availability event only on the
// transition into "removed" so repeated rechecks don't spam the history.
func (s *Store) MarkRepoRemoved(ctx context.Context, repoID uuid.UUID, detail string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var wasRemoved bool
	if err := tx.QueryRow(ctx, `SELECT removed_at IS NOT NULL FROM repos WHERE id = $1`, repoID).Scan(&wasRemoved); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE repos
		SET removed_at = COALESCE(removed_at, NOW()),
		    scan_status = 'removed',
		    last_scanned_at = NOW(),
		    updated_at = NOW()
		WHERE id = $1`, repoID); err != nil {
		return err
	}
	if !wasRemoved {
		if _, err := tx.Exec(ctx,
			`INSERT INTO repo_availability_events (repo_id, status, detail) VALUES ($1, 'removed', $2)`,
			repoID, detail); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// MarkRepoRestored clears the removed flag when a previously-removed repo is
// reachable again (e.g. a private repo made public once more), logging the
// restoration. A no-op if the repo was not marked removed.
func (s *Store) MarkRepoRestored(ctx context.Context, repoID uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var wasRemoved bool
	if err := tx.QueryRow(ctx, `SELECT removed_at IS NOT NULL FROM repos WHERE id = $1`, repoID).Scan(&wasRemoved); err != nil {
		return err
	}
	if !wasRemoved {
		return tx.Commit(ctx)
	}
	if _, err := tx.Exec(ctx, `UPDATE repos SET removed_at = NULL, updated_at = NOW() WHERE id = $1`, repoID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx,
		`INSERT INTO repo_availability_events (repo_id, status, detail) VALUES ($1, 'restored', '')`,
		repoID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ListAvailabilityEvents returns a repo's reachability history, newest first.
func (s *Store) ListAvailabilityEvents(ctx context.Context, repoID uuid.UUID) ([]AvailabilityEvent, error) {
	const q = `
		SELECT id, repo_id, status, detail, observed_at
		FROM repo_availability_events
		WHERE repo_id = $1
		ORDER BY observed_at DESC
	`
	rows, err := s.pool.Query(ctx, q, repoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []AvailabilityEvent
	for rows.Next() {
		var e AvailabilityEvent
		if err := rows.Scan(&e.ID, &e.RepoID, &e.Status, &e.Detail, &e.ObservedAt); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	if events == nil {
		events = []AvailabilityEvent{}
	}
	return events, rows.Err()
}

// ListRemovedReposToRecheck returns removed repos last checked before the
// cutoff, so a slow pass can see whether a renamed/privated repo has come back.
func (s *Store) ListRemovedReposToRecheck(ctx context.Context, lastCheckedBefore time.Time, limit int) ([]Repo, error) {
	if limit <= 0 {
		limit = 200
	}
	const q = `
		SELECT id, forge, owner, name, clone_url, default_branch, last_scanned_at, scan_status, stars, created_at, updated_at
		FROM repos
		WHERE removed_at IS NOT NULL
		  AND (last_scanned_at IS NULL OR last_scanned_at < $1)
		ORDER BY last_scanned_at NULLS FIRST
		LIMIT $2
	`
	rows, err := s.pool.Query(ctx, q, lastCheckedBefore, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var repos []Repo
	for rows.Next() {
		var r Repo
		var starsCol sql.NullInt32
		if err := rows.Scan(
			&r.ID, &r.Forge, &r.Owner, &r.Name, &r.CloneURL, &r.DefaultBranch,
			&r.LastScannedAt, &r.ScanStatus, &starsCol, &r.CreatedAt, &r.UpdatedAt,
		); err != nil {
			return nil, err
		}
		r.Stars = intPtrFromNull(starsCol)
		repos = append(repos, r)
	}
	if repos == nil {
		repos = []Repo{}
	}
	return repos, rows.Err()
}

func (s *Store) StartScanRun(ctx context.Context, repoID uuid.UUID) (uuid.UUID, error) {
	const q = `INSERT INTO scan_runs (repo_id, status) VALUES ($1, 'running') RETURNING id`
	var id uuid.UUID
	err := s.pool.QueryRow(ctx, q, repoID).Scan(&id)
	return id, err
}

func (s *Store) FinishScanRun(ctx context.Context, runID uuid.UUID, status string, errMsg *string) error {
	const q = `UPDATE scan_runs SET status = $2, finished_at = NOW(), error = $3 WHERE id = $1`
	_, err := s.pool.Exec(ctx, q, runID, status, errMsg)
	return err
}

// UpsertLicenseContent stores a license file's text keyed by its content hash.
// Deduplicated: a hash already present is left untouched.
func (s *Store) UpsertLicenseContent(ctx context.Context, sha256, body string) error {
	if sha256 == "" || body == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO license_contents (sha256, body) VALUES ($1, $2)
		ON CONFLICT (sha256) DO NOTHING`, sha256, body)
	return err
}

// GetLicenseContents returns the stored body for each of the given content
// hashes that is present (missing hashes are simply absent from the map).
func (s *Store) GetLicenseContents(ctx context.Context, hashes []string) (map[string]string, error) {
	out := make(map[string]string, len(hashes))
	if len(hashes) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx,
		`SELECT sha256, body FROM license_contents WHERE sha256 = ANY($1)`, hashes)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var h, b string
		if err := rows.Scan(&h, &b); err != nil {
			return nil, err
		}
		out[h] = b
	}
	return out, rows.Err()
}

func (s *Store) UpsertLicenseEvent(ctx context.Context, e LicenseEvent) error {
	const q = `
		INSERT INTO license_events (
			repo_id, commit_sha, committed_at, author_name, license_path,
			content_sha256, spdx_id, confidence, matched_license, is_rename
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (repo_id, commit_sha, license_path) DO UPDATE SET
			content_sha256 = EXCLUDED.content_sha256,
			spdx_id = EXCLUDED.spdx_id,
			confidence = EXCLUDED.confidence,
			matched_license = EXCLUDED.matched_license,
			is_rename = EXCLUDED.is_rename
	`
	_, err := s.pool.Exec(ctx, q,
		e.RepoID, e.CommitSHA, e.CommittedAt, e.AuthorName, e.LicensePath,
		e.ContentSHA256, e.SPDXID, e.Confidence, e.MatchedLicense, e.IsRename,
	)
	return err
}

func (s *Store) ListTimeline(ctx context.Context, repoID uuid.UUID) ([]LicenseEvent, error) {
	const q = `
		SELECT id, repo_id, commit_sha, committed_at, author_name, license_path,
		       content_sha256, spdx_id, confidence, matched_license, is_rename
		FROM license_events
		WHERE repo_id = $1
		ORDER BY committed_at DESC
	`
	rows, err := s.pool.Query(ctx, q, repoID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []LicenseEvent
	for rows.Next() {
		var e LicenseEvent
		if err := rows.Scan(
			&e.ID, &e.RepoID, &e.CommitSHA, &e.CommittedAt, &e.AuthorName, &e.LicensePath,
			&e.ContentSHA256, &e.SPDXID, &e.Confidence, &e.MatchedLicense, &e.IsRename,
		); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, rows.Err()
}

func (s *Store) LastContentHash(ctx context.Context, repoID uuid.UUID) (string, error) {
	const q = `
		SELECT content_sha256 FROM license_events
		WHERE repo_id = $1
		ORDER BY committed_at DESC
		LIMIT 1
	`
	var hash string
	err := s.pool.QueryRow(ctx, q, repoID).Scan(&hash)
	if err != nil {
		return "", err
	}
	return hash, nil
}

func (s *Store) ListReposNeedingRescan(ctx context.Context, olderThan time.Time) ([]Repo, error) {
	const q = `
		SELECT id, forge, owner, name, clone_url, default_branch, last_scanned_at, scan_status, stars, created_at, updated_at
		FROM repos
		WHERE removed_at IS NULL
		  AND (last_scanned_at IS NULL OR last_scanned_at < $1)
		ORDER BY last_scanned_at NULLS FIRST
	`
	rows, err := s.pool.Query(ctx, q, olderThan)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var repos []Repo
	for rows.Next() {
		var r Repo
		var starsCol sql.NullInt32
		if err := rows.Scan(
			&r.ID, &r.Forge, &r.Owner, &r.Name, &r.CloneURL, &r.DefaultBranch,
			&r.LastScannedAt, &r.ScanStatus, &starsCol, &r.CreatedAt, &r.UpdatedAt,
		); err != nil {
			return nil, err
		}
		r.Stars = intPtrFromNull(starsCol)
		repos = append(repos, r)
	}
	return repos, rows.Err()
}

func (s *Store) ListReposNeedingReclassification(ctx context.Context) ([]Repo, error) {
	const q = `
		SELECT DISTINCT r.id, r.forge, r.owner, r.name, r.clone_url, r.default_branch,
		       r.last_scanned_at, r.scan_status, r.stars, r.created_at, r.updated_at
		FROM repos r
		JOIN license_events le ON le.repo_id = r.id
		WHERE r.removed_at IS NULL
		  AND (le.spdx_id = 'NOASSERTION'
		   OR le.spdx_id ILIKE 'License:%'
		   OR le.matched_license ILIKE 'License:%'
		   OR (le.confidence > 0 AND le.confidence < 80 AND le.spdx_id = 'NOASSERTION'))
		ORDER BY r.owner, r.name
	`
	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var repos []Repo
	for rows.Next() {
		var r Repo
		var starsCol sql.NullInt32
		if err := rows.Scan(
			&r.ID, &r.Forge, &r.Owner, &r.Name, &r.CloneURL, &r.DefaultBranch,
			&r.LastScannedAt, &r.ScanStatus, &starsCol, &r.CreatedAt, &r.UpdatedAt,
		); err != nil {
			return nil, err
		}
		r.Stars = intPtrFromNull(starsCol)
		repos = append(repos, r)
	}
	if repos == nil {
		repos = []Repo{}
	}
	return repos, rows.Err()
}

func (s *Store) RepoExists(ctx context.Context, forge, owner, name string) (bool, error) {
	const q = `SELECT EXISTS(SELECT 1 FROM repos WHERE forge = $1 AND owner = $2 AND name = $3)`
	var exists bool
	err := s.pool.QueryRow(ctx, q, forge, owner, name).Scan(&exists)
	return exists, err
}

func (s *Store) GetStats(ctx context.Context) (Stats, error) {
	const q = `
		SELECT
			(SELECT COUNT(*) FROM repos),
			(SELECT COUNT(*) FROM license_events WHERE committed_at <= NOW()),
			(SELECT COUNT(*) FROM license_events WHERE committed_at > NOW() - INTERVAL '30 days' AND committed_at <= NOW())
	`
	var st Stats
	err := s.pool.QueryRow(ctx, q).Scan(&st.RepoCount, &st.LicenseEventCount, &st.RecentChanges)
	return st, err
}

// GetMetrics powers the /stats page. The two window-function queries scan the
// whole license_events table, so the endpoint response is cached by the web
// layer (longer than the usual 60s) rather than hit on every request. Future
// dated commits (some repos have bogus committer dates) are excluded via
// committed_at <= NOW() so they never skew the charts.
func (s *Store) GetMetrics(ctx context.Context) (Metrics, error) {
	var m Metrics

	if err := s.pool.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM repos),
			(SELECT COUNT(*) FROM repos WHERE last_scanned_at IS NOT NULL),
			(SELECT COUNT(*) FROM license_events WHERE committed_at <= NOW())
	`).Scan(&m.RepoCount, &m.ScannedCount, &m.LicenseEventCount); err != nil {
		return m, err
	}

	// A transition is an event whose SPDX differs from the same repo's previous
	// event (i.e. the project actually changed its declared license).
	if err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM (
			SELECT spdx_id,
			       LAG(spdx_id) OVER (PARTITION BY repo_id ORDER BY committed_at) AS prev
			FROM license_events
			WHERE committed_at <= NOW()
		) t
		WHERE prev IS NOT NULL AND prev <> '' AND spdx_id <> '' AND prev <> spdx_id
	`).Scan(&m.TransitionCount); err != nil {
		return m, err
	}

	// Top current licenses: each repo's most recent (non-future) license.
	rows, err := s.pool.Query(ctx, `
		SELECT spdx, COUNT(*) AS n FROM (
			SELECT DISTINCT ON (repo_id) spdx_id AS spdx
			FROM license_events
			WHERE committed_at <= NOW()
			ORDER BY repo_id, committed_at DESC
		) t
		WHERE spdx <> '' AND spdx <> 'NOASSERTION'
		GROUP BY spdx
		ORDER BY n DESC
		LIMIT 12
	`)
	if err != nil {
		return m, err
	}
	for rows.Next() {
		var lc LicenseCount
		if err := rows.Scan(&lc.SPDX, &lc.Count); err != nil {
			rows.Close()
			return m, err
		}
		m.TopLicenses = append(m.TopLicenses, lc)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return m, err
	}

	// License transitions per month over roughly the last two years.
	mrows, err := s.pool.Query(ctx, `
		SELECT to_char(date_trunc('month', committed_at), 'YYYY-MM') AS mon, COUNT(*) AS n
		FROM (
			SELECT committed_at, spdx_id,
			       LAG(spdx_id) OVER (PARTITION BY repo_id ORDER BY committed_at) AS prev
			FROM license_events
			WHERE committed_at <= NOW()
		) t
		WHERE prev IS NOT NULL AND prev <> '' AND spdx_id <> '' AND prev <> spdx_id
		  AND committed_at >= date_trunc('month', NOW()) - INTERVAL '23 months'
		GROUP BY mon
		ORDER BY mon
	`)
	if err != nil {
		return m, err
	}
	for mrows.Next() {
		var mc MonthCount
		if err := mrows.Scan(&mc.Month, &mc.Count); err != nil {
			mrows.Close()
			return m, err
		}
		m.TransitionsByMonth = append(m.TransitionsByMonth, mc)
	}
	mrows.Close()
	if err := mrows.Err(); err != nil {
		return m, err
	}

	if m.TopLicenses == nil {
		m.TopLicenses = []LicenseCount{}
	}
	if m.TransitionsByMonth == nil {
		m.TransitionsByMonth = []MonthCount{}
	}
	return m, nil
}

type SearchParams struct {
	Query string
	SPDX  string
	Forge string
	Page  int
	Limit int
}

func (s *Store) SearchRepos(ctx context.Context, p SearchParams) ([]Repo, int, error) {
	if p.Page < 1 {
		p.Page = 1
	}
	if p.Limit <= 0 || p.Limit > 100 {
		p.Limit = 20
	}
	offset := (p.Page - 1) * p.Limit

	where := "WHERE 1=1"
	args := []any{}
	argN := 1
	queryArgN := 0

	if p.Query != "" {
		queryArgN = argN
		where += fmt.Sprintf(" AND lower(r.owner || '/' || r.name) LIKE '%%' || lower($%d) || '%%'", argN)
		args = append(args, p.Query)
		argN++
	}
	if p.Forge != "" {
		where += fmt.Sprintf(" AND r.forge = $%d", argN)
		args = append(args, p.Forge)
		argN++
	}
	if p.SPDX != "" {
		where += fmt.Sprintf(" AND (LOWER(le.spdx_id) = LOWER($%d) OR LOWER(le.matched_license) = LOWER($%d))", argN, argN)
		args = append(args, p.SPDX)
		argN++
	}

	countQ := fmt.Sprintf(`
		SELECT COUNT(*) FROM repos r
		LEFT JOIN LATERAL (
			SELECT spdx_id, matched_license FROM license_events
			WHERE repo_id = r.id ORDER BY committed_at DESC LIMIT 1
		) le ON true
		%s`, where)

	var total int
	if err := s.pool.QueryRow(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	listQ := fmt.Sprintf(`
		SELECT r.id, r.forge, r.owner, r.name, r.clone_url, r.default_branch,
		       r.last_scanned_at, r.scan_status, r.stars, r.created_at, r.updated_at,
		       r.removed_at,
		       COALESCE(le.spdx_id, ''), COALESCE(le.matched_license, '')
		FROM repos r
		LEFT JOIN LATERAL (
			SELECT spdx_id, matched_license FROM license_events
			WHERE repo_id = r.id ORDER BY committed_at DESC LIMIT 1
		) le ON true
		%s
		ORDER BY %s
		LIMIT $%d OFFSET $%d`, where, searchOrderBy(p.Query, queryArgN), argN, argN+1)

	args = append(args, p.Limit, offset)
	rows, err := s.pool.Query(ctx, listQ, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var repos []Repo
	for rows.Next() {
		var r Repo
		var starsCol sql.NullInt32
		if err := rows.Scan(
			&r.ID, &r.Forge, &r.Owner, &r.Name, &r.CloneURL, &r.DefaultBranch,
			&r.LastScannedAt, &r.ScanStatus, &starsCol, &r.CreatedAt, &r.UpdatedAt,
			&r.RemovedAt,
			&r.CurrentSPDX, &r.CurrentLicense,
		); err != nil {
			return nil, 0, err
		}
		r.Stars = intPtrFromNull(starsCol)
		repos = append(repos, r)
	}
	if repos == nil {
		repos = []Repo{}
	}
	return repos, total, rows.Err()
}

func searchOrderBy(query string, queryArgN int) string {
	if query == "" {
		return "r.stars DESC NULLS LAST, r.owner, r.name"
	}
	// Rank: exact owner/name, then exact repo name, then name prefix, then
	// owner prefix, then any substring match. Within a tier, most-starred first
	// so the best-known match surfaces (e.g. "react" -> facebook/react).
	return fmt.Sprintf(`CASE
		WHEN LOWER(r.owner || '/' || r.name) = LOWER($%d) THEN 0
		WHEN LOWER(r.name) = LOWER($%d) THEN 1
		WHEN LOWER(r.name) LIKE LOWER($%d) || '%%' THEN 2
		WHEN LOWER(r.owner) LIKE LOWER($%d) || '%%' THEN 3
		ELSE 4
	END, r.stars DESC NULLS LAST, r.owner, r.name`, queryArgN, queryArgN, queryArgN, queryArgN)
}

func (s *Store) RecentLicenseChanges(ctx context.Context, page, limit int) ([]LicenseEvent, []Repo, int, error) {
	if page < 1 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit

	// Count distinct repos, not events: the feed shows one row per repo (its
	// most recent license change), so a single repo with many changes does
	// not flood or duplicate the list.
	// Exclude future-dated commits: a few repos carry bogus committer dates
	// (e.g. year 2063), which would otherwise dominate the "most recent" feed.
	// The repos stay scanned and keep their full timeline on the repo page.
	var total int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(DISTINCT repo_id) FROM license_events WHERE committed_at <= NOW()`).Scan(&total); err != nil {
		return nil, nil, 0, err
	}

	const q = `
		SELECT
			le.id, le.repo_id, le.commit_sha, le.committed_at, le.author_name, le.license_path,
			le.content_sha256, le.spdx_id, le.confidence, le.matched_license, le.is_rename,
			r.id, r.forge, r.owner, r.name, r.clone_url, r.default_branch,
			r.last_scanned_at, r.scan_status, r.stars, r.created_at, r.updated_at
		FROM (
			SELECT DISTINCT ON (repo_id) *
			FROM license_events
			WHERE committed_at <= NOW()
			ORDER BY repo_id, committed_at DESC
		) le
		JOIN repos r ON r.id = le.repo_id
		ORDER BY le.committed_at DESC
		LIMIT $1 OFFSET $2
	`
	rows, err := s.pool.Query(ctx, q, limit, offset)
	if err != nil {
		return nil, nil, 0, err
	}
	defer rows.Close()

	var events []LicenseEvent
	var repos []Repo
	for rows.Next() {
		var e LicenseEvent
		var r Repo
		var starsCol sql.NullInt32
		if err := rows.Scan(
			&e.ID, &e.RepoID, &e.CommitSHA, &e.CommittedAt, &e.AuthorName, &e.LicensePath,
			&e.ContentSHA256, &e.SPDXID, &e.Confidence, &e.MatchedLicense, &e.IsRename,
			&r.ID, &r.Forge, &r.Owner, &r.Name, &r.CloneURL, &r.DefaultBranch,
			&r.LastScannedAt, &r.ScanStatus, &starsCol, &r.CreatedAt, &r.UpdatedAt,
		); err != nil {
			return nil, nil, 0, err
		}
		r.Stars = intPtrFromNull(starsCol)
		events = append(events, e)
		repos = append(repos, r)
	}
	return events, repos, total, rows.Err()
}

func (s *Store) ListReposMissingStars(ctx context.Context, limit int) ([]Repo, error) {
	if limit <= 0 {
		limit = 100
	}
	const q = `
		SELECT id, forge, owner, name, clone_url, default_branch, last_scanned_at, scan_status, stars, created_at, updated_at
		FROM repos
		WHERE forge = 'github' AND stars IS NULL AND removed_at IS NULL
		ORDER BY updated_at DESC
		LIMIT $1
	`
	rows, err := s.pool.Query(ctx, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var repos []Repo
	for rows.Next() {
		var r Repo
		var starsCol sql.NullInt32
		if err := rows.Scan(
			&r.ID, &r.Forge, &r.Owner, &r.Name, &r.CloneURL, &r.DefaultBranch,
			&r.LastScannedAt, &r.ScanStatus, &starsCol, &r.CreatedAt, &r.UpdatedAt,
		); err != nil {
			return nil, err
		}
		r.Stars = intPtrFromNull(starsCol)
		repos = append(repos, r)
	}
	if repos == nil {
		repos = []Repo{}
	}
	return repos, rows.Err()
}

func (s *Store) SetRepoStars(ctx context.Context, repoID uuid.UUID, stars int) error {
	const q = `UPDATE repos SET stars = $2, updated_at = NOW() WHERE id = $1`
	_, err := s.pool.Exec(ctx, q, repoID, stars)
	return err
}

// GetCrawlCursor returns the persisted cursor for a named crawler, or an
// empty string if none has been stored yet.
func (s *Store) GetCrawlCursor(ctx context.Context, id string) (string, error) {
	const q = `SELECT cursor FROM crawl_state WHERE id = $1`
	var cursor string
	err := s.pool.QueryRow(ctx, q, id).Scan(&cursor)
	if err == pgx.ErrNoRows {
		return "", nil
	}
	return cursor, err
}

// SetCrawlCursor stores the cursor for a named crawler, creating the row on
// first write.
func (s *Store) SetCrawlCursor(ctx context.Context, id, cursor string) error {
	const q = `
		INSERT INTO crawl_state (id, cursor) VALUES ($1, $2)
		ON CONFLICT (id) DO UPDATE SET cursor = EXCLUDED.cursor, updated_at = NOW()
	`
	_, err := s.pool.Exec(ctx, q, id, cursor)
	return err
}

func intPtrFromNull(n sql.NullInt32) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int32)
	return &v
}
