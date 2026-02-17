-- +goose Up
ALTER TABLE person_daily_commits DROP CONSTRAINT person_daily_commits_pkey;
ALTER TABLE person_daily_commits ADD COLUMN project_id INT NOT NULL DEFAULT 0;
ALTER TABLE person_daily_commits
    ADD CONSTRAINT person_daily_commits_pkey PRIMARY KEY (person_key, activity_date, project_id);

-- +goose Down
ALTER TABLE person_daily_commits DROP CONSTRAINT person_daily_commits_pkey;
ALTER TABLE person_daily_commits DROP COLUMN project_id;
ALTER TABLE person_daily_commits
    ADD CONSTRAINT person_daily_commits_pkey PRIMARY KEY (person_key, activity_date);
