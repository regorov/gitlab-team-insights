-- +goose Up
CREATE TABLE IF NOT EXISTS jira_activity (
    id BIGSERIAL PRIMARY KEY,
    issue_key TEXT NOT NULL,
    project_key TEXT NOT NULL,
    epic_key TEXT,
    component TEXT,
    person_key TEXT NOT NULL,
    person_name TEXT,
    activity_type TEXT NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    details TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX IF NOT EXISTS jira_activity_unique_event
    ON jira_activity (
        issue_key,
        person_key,
        activity_type,
        occurred_at,
        LEFT(COALESCE(details, ''), 64)
    );

-- +goose Down
DROP TABLE IF EXISTS jira_activity;
