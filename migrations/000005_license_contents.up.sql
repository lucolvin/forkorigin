-- Stores the raw text of each distinct license file, keyed by its content hash
-- (the same content_sha256 already recorded on license_events). Deduplicated:
-- many repos share identical license text, so one row serves every event with
-- that hash. This backs the on-site license diffs between consecutive events.
CREATE TABLE IF NOT EXISTS license_contents (
    sha256 TEXT PRIMARY KEY,
    body TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
