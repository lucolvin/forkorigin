-- Performance indexes for scale (see store.go hot paths).

-- Homepage stats "changes in last 30 days" and the recent-feed outer sort
-- filter/sort license_events by committed_at alone; the existing composite
-- (repo_id, committed_at) can't serve a committed_at-only range.
CREATE INDEX IF NOT EXISTS idx_license_events_committed
    ON license_events (committed_at DESC);

-- Scheduler's "repos due for rescan" query:
--   WHERE last_scanned_at IS NULL OR last_scanned_at < $1
--   ORDER BY last_scanned_at NULLS FIRST
CREATE INDEX IF NOT EXISTS idx_repos_last_scanned
    ON repos (last_scanned_at NULLS FIRST);

-- Substring repo search (owner/name) uses LIKE '%term%', which a btree can't
-- accelerate. A trigram GIN index does (for patterns >= 3 chars).
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE INDEX IF NOT EXISTS idx_repos_name_trgm
    ON repos USING gin (lower(owner || '/' || name) gin_trgm_ops);
