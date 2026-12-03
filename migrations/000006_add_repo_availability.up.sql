-- Track repos that drop out of forge visibility and may later come back.
--
-- A git clone 404 cannot distinguish deleted / renamed / made-private, so we
-- record the neutral fact "no longer reachable" rather than "deleted". The
-- repo stays in the corpus for historical reference; removed_at is the fast
-- denormalized flag that takes it out of the scan rotation.
ALTER TABLE repos ADD COLUMN removed_at TIMESTAMPTZ;

-- Partial indexes keep the two hot paths cheap: the normal rescan sweep (active
-- repos only) and the slow removed-repo recheck sweep.
CREATE INDEX idx_repos_active_rescan ON repos (last_scanned_at) WHERE removed_at IS NULL;
CREATE INDEX idx_repos_removed_recheck ON repos (last_scanned_at) WHERE removed_at IS NOT NULL;

-- Immutable availability history, so a privated-then-public round-trip reads as
-- "... -> removed (date) -> restored (date) -> ..." in the timeline. Clearing
-- removed_at on the repo does not erase that a removal ever happened.
CREATE TABLE repo_availability_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    repo_id UUID NOT NULL REFERENCES repos(id) ON DELETE CASCADE,
    status TEXT NOT NULL,            -- 'removed' (no longer reachable) | 'restored' (reachable again)
    detail TEXT NOT NULL DEFAULT '',
    observed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_repo_avail_repo ON repo_availability_events (repo_id, observed_at);
