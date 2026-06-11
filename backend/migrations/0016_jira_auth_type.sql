-- +goose Up
-- Explicit Jira auth mode so we don't have to infer Cloud vs Data Center from
-- whether the email field is empty.
--   cloud → Basic(email:apiToken)      (Jira Cloud)
--   pat   → Bearer(token)              (Jira Data Center/Server personal access token)
--   basic → Basic(username:password)   (Jira Data Center/Server, basic auth)
-- Empty value keeps the legacy heuristic (email present → Basic, else Bearer).
ALTER TABLE settings
    ADD COLUMN IF NOT EXISTS jira_auth_type TEXT;

-- +goose Down
ALTER TABLE settings DROP COLUMN IF EXISTS jira_auth_type;
