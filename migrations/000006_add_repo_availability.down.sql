DROP TABLE IF EXISTS repo_availability_events;
DROP INDEX IF EXISTS idx_repos_removed_recheck;
DROP INDEX IF EXISTS idx_repos_active_rescan;
ALTER TABLE repos DROP COLUMN IF EXISTS removed_at;
