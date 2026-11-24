CREATE EXTENSION IF NOT EXISTS "pgcrypto";

CREATE TABLE repos (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    forge TEXT NOT NULL,
    owner TEXT NOT NULL,
    name TEXT NOT NULL,
    clone_url TEXT NOT NULL,
    default_branch TEXT NOT NULL DEFAULT 'main',
    last_scanned_at TIMESTAMPTZ,
    scan_status TEXT NOT NULL DEFAULT 'pending',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (forge, owner, name)
);

CREATE TABLE license_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    repo_id UUID NOT NULL REFERENCES repos(id) ON DELETE CASCADE,
    commit_sha TEXT NOT NULL,
    committed_at TIMESTAMPTZ NOT NULL,
    author_name TEXT NOT NULL DEFAULT '',
    license_path TEXT NOT NULL,
    content_sha256 TEXT NOT NULL,
    spdx_id TEXT NOT NULL DEFAULT 'NOASSERTION',
    confidence REAL NOT NULL DEFAULT 0,
    matched_license TEXT NOT NULL DEFAULT '',
    is_rename BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (repo_id, commit_sha, license_path)
);

CREATE TABLE scan_runs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    repo_id UUID NOT NULL REFERENCES repos(id) ON DELETE CASCADE,
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at TIMESTAMPTZ,
    status TEXT NOT NULL DEFAULT 'running',
    error TEXT
);

CREATE INDEX idx_license_events_repo_committed ON license_events (repo_id, committed_at);
CREATE INDEX idx_license_events_spdx ON license_events (spdx_id);
CREATE INDEX idx_repos_search ON repos USING GIN (to_tsvector('english', owner || ' ' || name));
CREATE INDEX idx_scan_runs_repo ON scan_runs (repo_id, started_at DESC);
