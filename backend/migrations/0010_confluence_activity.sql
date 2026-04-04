-- +goose Up
CREATE TABLE IF NOT EXISTS confluence_activity (
    id BIGSERIAL PRIMARY KEY,
    content_id TEXT NOT NULL,
    content_type TEXT NOT NULL,
    space_key TEXT NOT NULL,
    person_key TEXT NOT NULL,
    person_name TEXT,
    activity_type TEXT NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    details TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS confluence_activity_unique_event
    ON confluence_activity (
        content_id,
        person_key,
        activity_type,
        occurred_at,
        LEFT(COALESCE(details, ''), 64),
        md5(COALESCE(details, ''))
    );

-- +goose Down
DROP TABLE IF EXISTS confluence_activity;
