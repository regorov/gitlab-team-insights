-- +goose Up
ALTER TABLE settings
    ADD COLUMN IF NOT EXISTS confluence_base_url TEXT DEFAULT '',
    ADD COLUMN IF NOT EXISTS confluence_space_keys TEXT DEFAULT '',
    ADD COLUMN IF NOT EXISTS confluence_email TEXT DEFAULT '',
    ADD COLUMN IF NOT EXISTS confluence_token TEXT DEFAULT '';

-- +goose Down
ALTER TABLE settings
    DROP COLUMN IF EXISTS confluence_base_url,
    DROP COLUMN IF EXISTS confluence_space_keys,
    DROP COLUMN IF EXISTS confluence_email,
    DROP COLUMN IF EXISTS confluence_token;
