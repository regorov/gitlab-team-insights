package database

import (
	"database/sql"

	"github.com/pressly/goose/v3"
	"github.com/regorov/gitlab-team-insights/backend/migrations"
)

// Migrate applies database migrations bundled with the application binary.
func Migrate(db *sql.DB) error {
	goose.SetBaseFS(migrations.Files)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	return goose.Up(db, ".")
}
