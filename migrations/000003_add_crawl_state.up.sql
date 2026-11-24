CREATE TABLE crawl_state (
    id         TEXT PRIMARY KEY,
    cursor     TEXT NOT NULL DEFAULT '',
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
