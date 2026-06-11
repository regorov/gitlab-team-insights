-- +goose Up
ALTER TABLE jira_issues
    ADD COLUMN IF NOT EXISTS description TEXT;

-- Back-fill from already-stored raw_json so we don't need to re-sync.
-- For instances where description is plain text it's a string;
-- for ADF (Cloud) it's a JSON object — store the JSON-stringified form.
UPDATE jira_issues
SET description = CASE
    WHEN jsonb_typeof(raw_json -> 'fields' -> 'description') = 'string'
        THEN raw_json -> 'fields' ->> 'description'
    WHEN raw_json -> 'fields' -> 'description' IS NULL
        OR jsonb_typeof(raw_json -> 'fields' -> 'description') = 'null'
        THEN NULL
    ELSE (raw_json -> 'fields' -> 'description')::text
END
WHERE description IS NULL;

-- +goose Down
ALTER TABLE jira_issues DROP COLUMN IF EXISTS description;
