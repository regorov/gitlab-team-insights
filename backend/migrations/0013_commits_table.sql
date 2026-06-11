-- +goose Up
CREATE TABLE IF NOT EXISTS commits (
    sha          TEXT        NOT NULL,
    project_id   INT         NOT NULL,
    person_key   TEXT        NOT NULL,
    committed_at TIMESTAMPTZ NOT NULL,
    title        TEXT        NOT NULL DEFAULT '',
    web_url      TEXT        NOT NULL DEFAULT '',
    PRIMARY KEY (sha, project_id)
);

CREATE INDEX IF NOT EXISTS commits_person_date ON commits (person_key, committed_at);

-- +goose Down
DROP TABLE IF EXISTS commits;
