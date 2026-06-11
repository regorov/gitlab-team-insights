-- +goose Up
ALTER TABLE person_daily_commits
    ADD COLUMN lines_added INT NOT NULL DEFAULT 0,
    ADD COLUMN lines_removed INT NOT NULL DEFAULT 0;

ALTER TABLE daily_activity
    ADD COLUMN lines_added INT NOT NULL DEFAULT 0,
    ADD COLUMN lines_removed INT NOT NULL DEFAULT 0;

ALTER TABLE people_metrics
    ADD COLUMN lines_added INT NOT NULL DEFAULT 0,
    ADD COLUMN lines_removed INT NOT NULL DEFAULT 0;

ALTER TABLE project_metrics
    ADD COLUMN lines_added INT NOT NULL DEFAULT 0,
    ADD COLUMN lines_removed INT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE person_daily_commits DROP COLUMN lines_added, DROP COLUMN lines_removed;
ALTER TABLE daily_activity DROP COLUMN lines_added, DROP COLUMN lines_removed;
ALTER TABLE people_metrics DROP COLUMN lines_added, DROP COLUMN lines_removed;
ALTER TABLE project_metrics DROP COLUMN lines_added, DROP COLUMN lines_removed;
