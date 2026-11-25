DROP INDEX IF EXISTS idx_repos_name_trgm;
DROP INDEX IF EXISTS idx_repos_last_scanned;
DROP INDEX IF EXISTS idx_license_events_committed;
-- Leave the pg_trgm extension in place; dropping it is unnecessary and could
-- affect anything else that starts using it.
