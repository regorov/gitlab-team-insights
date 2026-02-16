-- +goose Up
CREATE TABLE IF NOT EXISTS settings (
    id SERIAL PRIMARY KEY,
    base_url TEXT NOT NULL DEFAULT 'https://gitlab.com',
    token TEXT,
    project_ids TEXT NOT NULL DEFAULT '',
    lookback_days INT NOT NULL DEFAULT 30,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO settings (id, base_url, project_ids)
VALUES (1, 'https://gitlab.com', '')
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS people_metrics (
    person_key TEXT PRIMARY KEY,
    name TEXT,
    username TEXT,
    avatar_url TEXT,
    total_commits INT NOT NULL DEFAULT 0,
    opened_merge_requests INT NOT NULL DEFAULT 0,
    merged_merge_requests INT NOT NULL DEFAULT 0,
    comments INT NOT NULL DEFAULT 0,
    last_activity TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS project_metrics (
    project_id BIGINT PRIMARY KEY,
    name TEXT,
    path_with_namespace TEXT,
    web_url TEXT,
    total_commits INT NOT NULL DEFAULT 0,
    opened_merge_requests INT NOT NULL DEFAULT 0,
    merged_merge_requests INT NOT NULL DEFAULT 0,
    last_activity TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS daily_activity (
    activity_date DATE PRIMARY KEY,
    commits INT NOT NULL DEFAULT 0,
    merge_requests INT NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS sync_runs (
    id SERIAL PRIMARY KEY,
    status TEXT NOT NULL,
    message TEXT,
    ran_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- +goose Down
DROP TABLE IF EXISTS sync_runs;
DROP TABLE IF EXISTS daily_activity;
DROP TABLE IF EXISTS project_metrics;
DROP TABLE IF EXISTS people_metrics;
DROP TABLE IF EXISTS settings;
