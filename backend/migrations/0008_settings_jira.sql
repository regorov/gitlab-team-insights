-- +goose Up
ALTER TABLE settings
    ADD COLUMN IF NOT EXISTS jira_base_url TEXT DEFAULT '',
    ADD COLUMN IF NOT EXISTS jira_project_keys TEXT DEFAULT '',
    ADD COLUMN IF NOT EXISTS jira_email TEXT DEFAULT '',
    ADD COLUMN IF NOT EXISTS jira_token TEXT DEFAULT '';

-- +goose Down
ALTER TABLE settings
    DROP COLUMN IF EXISTS jira_base_url,
    DROP COLUMN IF EXISTS jira_project_keys,
    DROP COLUMN IF EXISTS jira_email,
    DROP COLUMN IF EXISTS jira_token;
