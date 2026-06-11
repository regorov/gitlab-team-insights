-- +goose Up
CREATE TABLE IF NOT EXISTS jira_issues (
    issue_key TEXT PRIMARY KEY,
    project_key TEXT NOT NULL,
    summary TEXT,
    issue_type TEXT,
    status TEXT,
    status_category TEXT,
    priority TEXT,
    resolution TEXT,
    labels JSONB NOT NULL DEFAULT '[]'::jsonb,
    components JSONB NOT NULL DEFAULT '[]'::jsonb,
    fix_versions JSONB NOT NULL DEFAULT '[]'::jsonb,
    assignee_key TEXT,
    assignee_name TEXT,
    reporter_key TEXT,
    reporter_name TEXT,
    parent_key TEXT,
    issue_created_at TIMESTAMPTZ,
    issue_updated_at TIMESTAMPTZ,
    due_date DATE,
    raw_json JSONB NOT NULL,
    fetched_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS jira_issues_project_idx ON jira_issues (project_key);

ALTER TABLE jira_activity
    ADD COLUMN IF NOT EXISTS change_field TEXT,
    ADD COLUMN IF NOT EXISTS change_from TEXT,
    ADD COLUMN IF NOT EXISTS change_to TEXT;

-- +goose Down
ALTER TABLE jira_activity
    DROP COLUMN IF EXISTS change_field,
    DROP COLUMN IF EXISTS change_from,
    DROP COLUMN IF EXISTS change_to;

DROP INDEX IF EXISTS jira_issues_project_idx;
DROP TABLE IF EXISTS jira_issues;
