-- +goose Up
ALTER TABLE people_metrics
    ADD COLUMN IF NOT EXISTS email TEXT;

CREATE TABLE IF NOT EXISTS person_settings (
    person_key TEXT PRIMARY KEY,
    hidden BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- +goose Down
DROP TABLE IF EXISTS person_settings;
ALTER TABLE people_metrics
    DROP COLUMN IF EXISTS email;
