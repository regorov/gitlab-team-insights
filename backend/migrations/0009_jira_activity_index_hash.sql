-- +goose Up
DROP INDEX IF EXISTS jira_activity_unique_event;

CREATE UNIQUE INDEX jira_activity_unique_event
    ON jira_activity (
        issue_key,
        person_key,
        activity_type,
        occurred_at,
        LEFT(COALESCE(details, ''), 64),
        md5(COALESCE(details, ''))
    );

-- +goose Down
DROP INDEX IF EXISTS jira_activity_unique_event;

CREATE UNIQUE INDEX jira_activity_unique_event
    ON jira_activity (
        issue_key,
        person_key,
        activity_type,
        occurred_at,
        LEFT(COALESCE(details, ''), 64)
    );
