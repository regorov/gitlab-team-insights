-- +goose Up
ALTER TABLE settings
ADD COLUMN IF NOT EXISTS group_id BIGINT DEFAULT 0;

-- +goose Down
ALTER TABLE settings
DROP COLUMN IF EXISTS group_id;
