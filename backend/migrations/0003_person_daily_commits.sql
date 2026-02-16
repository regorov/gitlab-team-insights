-- +goose Up
CREATE TABLE IF NOT EXISTS person_daily_commits (
    person_key TEXT NOT NULL,
    activity_date DATE NOT NULL,
    commits INT NOT NULL DEFAULT 0,
    PRIMARY KEY (person_key, activity_date)
);

-- +goose Down
DROP TABLE IF EXISTS person_daily_commits;
