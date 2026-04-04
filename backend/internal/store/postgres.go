package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/regorov/gitlab-team-insights/backend/internal/models"
)

// PostgresStore implements Store backed by PostgreSQL.
type PostgresStore struct {
	db *sql.DB
}

// NewPostgres creates a Postgres-backed Store.
func NewPostgres(db *sql.DB) *PostgresStore {
	return &PostgresStore{db: db}
}

// GetSettings loads GitLab integration settings from database.
func (s *PostgresStore) GetSettings(ctx context.Context) (models.Settings, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id,
		       base_url,
		       COALESCE(token, ''),
		       project_ids,
		       lookback_days,
		       COALESCE(group_id, 0),
		       updated_at,
		       COALESCE(jira_base_url, ''),
		       jira_project_keys,
		       COALESCE(jira_email, ''),
		       COALESCE(jira_token, ''),
		       COALESCE(confluence_base_url, ''),
		       confluence_space_keys,
		       COALESCE(confluence_email, ''),
		       COALESCE(confluence_token, '')
		FROM settings WHERE id = 1`)

	var (
		record            models.Settings
		token             string
		rawIDs            string
		rawJiraKeys       sql.NullString
		rawConfluenceKeys sql.NullString
		jiraToken         string
		jiraBaseURL       string
		jiraEmail         string
		confluenceBaseURL string
		confluenceEmail   string
		confluenceToken   string
	)
	if err := row.Scan(&record.ID, &record.BaseURL, &token, &rawIDs, &record.LookbackDays, &record.GroupID, &record.UpdatedAt, &jiraBaseURL, &rawJiraKeys, &jiraEmail, &jiraToken, &confluenceBaseURL, &rawConfluenceKeys, &confluenceEmail, &confluenceToken); err != nil {
		return models.Settings{}, err
	}

	record.Token = token
	record.ProjectIDs = parseProjectIDs(rawIDs)
	record.JiraBaseURL = jiraBaseURL
	if rawJiraKeys.Valid {
		record.JiraProjectKeys = parseStringList(rawJiraKeys.String)
	}
	record.JiraEmail = jiraEmail
	record.JiraToken = jiraToken
	record.ConfluenceBaseURL = confluenceBaseURL
	if rawConfluenceKeys.Valid {
		record.ConfluenceSpaceKeys = parseStringList(rawConfluenceKeys.String)
	}
	record.ConfluenceEmail = confluenceEmail
	record.ConfluenceToken = confluenceToken
	return record, nil
}

// UpsertSettings creates or updates GitLab settings.
func (s *PostgresStore) UpsertSettings(ctx context.Context, settings models.Settings) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO settings (id, base_url, token, project_ids, lookback_days, group_id, jira_base_url, jira_project_keys, jira_email, jira_token, confluence_base_url, confluence_space_keys, confluence_email, confluence_token, updated_at)
		VALUES (1, $1, NULLIF($2, ''), $3, $4, NULLIF($5, 0), NULLIF($6, ''), $7, NULLIF($8, ''), NULLIF($9, ''), NULLIF($10, ''), $11, NULLIF($12, ''), NULLIF($13, ''), NOW())
		ON CONFLICT (id) DO UPDATE
		SET base_url = EXCLUDED.base_url,
		    token = EXCLUDED.token,
		    project_ids = EXCLUDED.project_ids,
		    lookback_days = EXCLUDED.lookback_days,
		    group_id = EXCLUDED.group_id,
		    jira_base_url = EXCLUDED.jira_base_url,
		    jira_project_keys = EXCLUDED.jira_project_keys,
		    jira_email = EXCLUDED.jira_email,
		    jira_token = EXCLUDED.jira_token,
		    confluence_base_url = EXCLUDED.confluence_base_url,
		    confluence_space_keys = EXCLUDED.confluence_space_keys,
		    confluence_email = EXCLUDED.confluence_email,
		    confluence_token = EXCLUDED.confluence_token,
		    updated_at = NOW()`,
		settings.BaseURL,
		settings.Token,
		joinProjectIDs(settings.ProjectIDs),
		settings.LookbackDays,
		settings.GroupID,
		settings.JiraBaseURL,
		joinStringList(settings.JiraProjectKeys),
		settings.JiraEmail,
		settings.JiraToken,
		settings.ConfluenceBaseURL,
		joinStringList(settings.ConfluenceSpaceKeys),
		settings.ConfluenceEmail,
		settings.ConfluenceToken,
	)
	return err
}

// ReplaceMetrics atomically updates aggregated metrics.
func (s *PostgresStore) ReplaceMetrics(ctx context.Context, snapshot SyncSnapshot) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM people_metrics`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM project_metrics`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM daily_activity`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM person_daily_commits`); err != nil {
		return err
	}

	if len(snapshot.People) > 0 {
		stmt, err := tx.PrepareContext(ctx, `
			INSERT INTO people_metrics (person_key, name, username, avatar_url, email, total_commits, opened_merge_requests, merged_merge_requests, comments, last_activity)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		`)
		if err != nil {
			return err
		}
		defer stmt.Close()

		for _, person := range snapshot.People {
			if _, err := stmt.ExecContext(ctx,
				person.PersonKey,
				person.Name,
				person.Username,
				person.AvatarURL,
				person.Email,
				person.TotalCommits,
				person.OpenedMergeRequests,
				person.MergedMergeRequests,
				person.Comments,
				nullTime(person.LastActivity),
			); err != nil {
				return err
			}
		}
	}

	if len(snapshot.Projects) > 0 {
		stmt, err := tx.PrepareContext(ctx, `
			INSERT INTO project_metrics (project_id, name, path_with_namespace, web_url, total_commits, opened_merge_requests, merged_merge_requests, last_activity)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		`)
		if err != nil {
			return err
		}
		defer stmt.Close()

		for _, project := range snapshot.Projects {
			if _, err := stmt.ExecContext(ctx,
				project.ProjectID,
				project.Name,
				project.PathWithNamespace,
				project.WebURL,
				project.TotalCommits,
				project.OpenedMergeRequests,
				project.MergedMergeRequests,
				nullTime(project.LastActivity),
			); err != nil {
				return err
			}
		}
	}

	if len(snapshot.Activities) > 0 {
		stmt, err := tx.PrepareContext(ctx, `
			INSERT INTO daily_activity (activity_date, commits, merge_requests)
			VALUES ($1,$2,$3)
		`)
		if err != nil {
			return err
		}
		defer stmt.Close()

		for _, activity := range snapshot.Activities {
			if _, err := stmt.ExecContext(ctx,
				activity.Date,
				activity.Commits,
				activity.MergeRequests,
			); err != nil {
				return err
			}
		}
	}

	if len(snapshot.DailyCommits) > 0 {
		stmt, err := tx.PrepareContext(ctx, `
			INSERT INTO person_daily_commits (person_key, activity_date, project_id, commits)
			VALUES ($1,$2,$3,$4)
		`)
		if err != nil {
			return err
		}
		defer stmt.Close()

		for _, entry := range snapshot.DailyCommits {
			if _, err := stmt.ExecContext(ctx,
				entry.PersonKey,
				entry.Date,
				entry.ProjectID,
				entry.Commits,
			); err != nil {
				return err
			}
		}
	}

	return tx.Commit()
}

// ReplaceJiraActivity upserts Jira events, ignoring duplicates.
func (s *PostgresStore) ReplaceJiraActivity(ctx context.Context, events []models.JiraActivityEvent) error {
	if len(events) == 0 {
		return nil
	}
	stmt, err := s.db.PrepareContext(ctx, `
		INSERT INTO jira_activity (
			issue_key, project_key, epic_key, component, person_key, person_name, activity_type, occurred_at, details
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT (
			issue_key,
			person_key,
			activity_type,
			occurred_at,
			LEFT(COALESCE(details, ''), 64),
			md5(COALESCE(details, ''))
		) DO NOTHING
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, event := range events {
		if _, err := stmt.ExecContext(ctx,
			event.IssueKey,
			event.ProjectKey,
			nullString(event.EpicKey),
			nullString(event.Component),
			event.PersonKey,
			nullString(event.PersonName),
			event.ActivityType,
			event.OccurredAt,
			nullString(event.Details),
		); err != nil {
			return err
		}
	}
	return nil
}

// ReplaceConfluenceActivity upserts Confluence events, ignoring duplicates.
func (s *PostgresStore) ReplaceConfluenceActivity(ctx context.Context, events []models.ConfluenceActivityEvent) error {
	if len(events) == 0 {
		return nil
	}
	stmt, err := s.db.PrepareContext(ctx, `
		INSERT INTO confluence_activity (
			content_id, content_type, space_key, person_key, person_name, activity_type, occurred_at, details
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (
			content_id,
			person_key,
			activity_type,
			occurred_at,
			LEFT(COALESCE(details, ''), 64),
			md5(COALESCE(details, ''))
		) DO NOTHING
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, event := range events {
		if _, err := stmt.ExecContext(ctx,
			event.ContentID,
			event.ContentType,
			event.SpaceKey,
			event.PersonKey,
			nullString(event.PersonName),
			event.ActivityType,
			event.OccurredAt,
			nullString(event.Details),
		); err != nil {
			return err
		}
	}
	return nil
}

func (s *PostgresStore) GetConfluenceMatrix(ctx context.Context, year, month int) (models.ConfluenceMatrix, error) {
	if year == 0 || month == 0 {
		now := time.Now()
		year = now.Year()
		month = int(now.Month())
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT person_key,
		       COALESCE(person_name, '') AS name,
		       occurred_at::date AS activity_date,
		       COUNT(*) AS events
		FROM confluence_activity
		WHERE EXTRACT(YEAR FROM occurred_at) = $1
		  AND EXTRACT(MONTH FROM occurred_at) = $2
		GROUP BY person_key, name, activity_date
		ORDER BY person_key ASC, activity_date ASC
	`, year, month)
	if err != nil {
		return models.ConfluenceMatrix{}, err
	}
	defer rows.Close()

	type personData struct {
		name  string
		daily map[int]int
		total int
	}
	data := map[string]*personData{}
	for rows.Next() {
		var (
			personKey string
			name      string
			date      time.Time
			count     int
		)
		if err := rows.Scan(&personKey, &name, &date, &count); err != nil {
			return models.ConfluenceMatrix{}, err
		}
		entry := data[personKey]
		if entry == nil {
			entry = &personData{
				name:  name,
				daily: map[int]int{},
			}
			data[personKey] = entry
		}
		day := date.Day()
		entry.daily[day] += count
		entry.total += count
	}
	if err := rows.Err(); err != nil {
		return models.ConfluenceMatrix{}, err
	}

	daysInMonth := time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
	days := make([]int, daysInMonth)
	for i := 0; i < daysInMonth; i++ {
		days[i] = i + 1
	}

	result := models.ConfluenceMatrix{
		Year:  year,
		Month: month,
		Days:  days,
		Rows:  []models.ConfluenceMatrixRow{},
	}
	for personKey, entry := range data {
		result.Rows = append(result.Rows, models.ConfluenceMatrixRow{
			PersonKey: personKey,
			Name:      entry.name,
			Daily:     entry.daily,
			Total:     entry.total,
		})
	}
	sort.Slice(result.Rows, func(i, j int) bool {
		if result.Rows[i].Total == result.Rows[j].Total {
			return result.Rows[i].PersonKey < result.Rows[j].PersonKey
		}
		return result.Rows[i].Total > result.Rows[j].Total
	})
	return result, nil
}

// GetOverview returns aggregated overview data for the requested period.
func (s *PostgresStore) GetOverview(ctx context.Context, days int) (models.Overview, error) {
	if days <= 0 {
		days = 30
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT activity_date, commits, merge_requests
		FROM daily_activity
		WHERE activity_date >= CURRENT_DATE - ($1::int - 1)
		ORDER BY activity_date ASC
	`, days)
	if err != nil {
		return models.Overview{}, err
	}
	defer rows.Close()

	var overview models.Overview
	for rows.Next() {
		var activity models.ActivityPoint
		if err := rows.Scan(&activity.Date, &activity.Commits, &activity.MergeRequests); err != nil {
			return models.Overview{}, err
		}
		overview.Activities = append(overview.Activities, activity)
		overview.Summary.TotalCommits += activity.Commits
		overview.Summary.TotalMergeRequests += activity.MergeRequests
	}
	if err := rows.Err(); err != nil {
		return models.Overview{}, err
	}

	topRows, err := s.db.QueryContext(ctx, `
		SELECT person_key, name, username, avatar_url, email, total_commits, opened_merge_requests, merged_merge_requests, comments, last_activity
		FROM people_metrics
		ORDER BY total_commits DESC
		LIMIT 5
	`)
	if err != nil {
		return models.Overview{}, err
	}
	defer topRows.Close()

	for topRows.Next() {
		person, err := scanPerson(topRows)
		if err != nil {
			return models.Overview{}, err
		}
		overview.TopPeople = append(overview.TopPeople, person)
	}
	if err := topRows.Err(); err != nil {
		return models.Overview{}, err
	}

	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM people_metrics`).Scan(&overview.Summary.ActivePeople); err != nil {
		return models.Overview{}, err
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM project_metrics`).Scan(&overview.Summary.ActiveProjects); err != nil {
		return models.Overview{}, err
	}

	return overview, nil
}

// ListPeople returns metrics for every contributor.
func (s *PostgresStore) ListPeople(ctx context.Context) ([]models.PersonMetrics, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT pm.person_key,
		       pm.name,
		       pm.username,
		       pm.avatar_url,
		       pm.email,
		       pm.total_commits,
		       pm.opened_merge_requests,
		       pm.merged_merge_requests,
		       pm.comments,
		       pm.last_activity,
		       pt.team_id,
		       t.name AS team_name,
		       COALESCE(ps.hidden, FALSE) AS hidden
		FROM people_metrics pm
		LEFT JOIN person_teams pt ON pt.person_key = pm.person_key
		LEFT JOIN teams t ON t.id = pt.team_id
		LEFT JOIN person_settings ps ON ps.person_key = pm.person_key
		ORDER BY pm.total_commits DESC, pm.person_key ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []models.PersonMetrics
	for rows.Next() {
		var (
			person models.PersonMetrics
			last   sql.NullTime
			tID    sql.NullInt64
			tName  sql.NullString
			email  sql.NullString
			hidden bool
		)
		if err := rows.Scan(
			&person.PersonKey,
			&person.Name,
			&person.Username,
			&person.AvatarURL,
			&email,
			&person.TotalCommits,
			&person.OpenedMergeRequests,
			&person.MergedMergeRequests,
			&person.Comments,
			&last,
			&tID,
			&tName,
			&hidden,
		); err != nil {
			return nil, err
		}
		if email.Valid {
			person.Email = email.String
		}
		if last.Valid {
			person.LastActivity = last.Time
		}
		if tID.Valid {
			id := int(tID.Int64)
			person.TeamID = &id
		}
		if tName.Valid {
			person.TeamName = tName.String
		}
		person.Hidden = hidden
		result = append(result, person)
	}
	return result, rows.Err()
}

// ListProjects returns aggregated metrics per project.
func (s *PostgresStore) ListProjects(ctx context.Context) ([]models.ProjectMetrics, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT project_id, name, path_with_namespace, web_url, total_commits, opened_merge_requests, merged_merge_requests, last_activity
		FROM project_metrics
		ORDER BY total_commits DESC, project_id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []models.ProjectMetrics
	for rows.Next() {
		var (
			project models.ProjectMetrics
			last    sql.NullTime
		)
		if err := rows.Scan(
			&project.ProjectID,
			&project.Name,
			&project.PathWithNamespace,
			&project.WebURL,
			&project.TotalCommits,
			&project.OpenedMergeRequests,
			&project.MergedMergeRequests,
			&last,
		); err != nil {
			return nil, err
		}
		if last.Valid {
			project.LastActivity = last.Time
		}
		result = append(result, project)
	}
	return result, rows.Err()
}

// GetLastSyncTime returns the timestamp of the latest sync run.
func (s *PostgresStore) GetLastSyncTime(ctx context.Context) (time.Time, error) {
	var ts time.Time
	err := s.db.QueryRowContext(ctx, `
		SELECT ran_at
		FROM sync_runs
		ORDER BY ran_at DESC
		LIMIT 1`).Scan(&ts)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, nil
	}
	return ts, err
}

// GetLastJiraEventTime returns the occurred_at of the most recent Jira event stored.
func (s *PostgresStore) GetLastJiraEventTime(ctx context.Context) (time.Time, error) {
	var ts time.Time
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(occurred_at), 'epoch') FROM jira_activity`).Scan(&ts)
	if err != nil {
		return time.Time{}, err
	}
	return ts, nil
}

// GetLastConfluenceEventTime returns the occurred_at of the most recent Confluence event stored.
func (s *PostgresStore) GetLastConfluenceEventTime(ctx context.Context) (time.Time, error) {
	var ts time.Time
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(occurred_at), 'epoch') FROM confluence_activity`).Scan(&ts)
	if err != nil {
		return time.Time{}, err
	}
	return ts, nil
}

// RecordSync stores information about a sync run.
func (s *PostgresStore) RecordSync(ctx context.Context, status, message string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sync_runs (status, message)
		VALUES ($1, NULLIF($2, ''))
	`, status, message)
	return err
}

// GetCommitCalendar returns commit counts per person for a month.
func (s *PostgresStore) GetCommitCalendar(ctx context.Context, year, month int, projectID *int) (models.CommitCalendar, error) {
	if year == 0 || month == 0 {
		now := time.Now()
		year = now.Year()
		month = int(now.Month())
	}
	query := `
		SELECT pdc.person_key,
		       COALESCE(pm.name, '') AS name,
		       COALESCE(pm.username, '') AS username,
		       pdc.activity_date,
		       SUM(pdc.commits) AS commits
		FROM person_daily_commits pdc
		LEFT JOIN people_metrics pm ON pm.person_key = pdc.person_key
		WHERE EXTRACT(YEAR FROM pdc.activity_date) = $1
		  AND EXTRACT(MONTH FROM pdc.activity_date) = $2
	`
	args := []interface{}{year, month}
	if projectID != nil && *projectID > 0 {
		query = fmt.Sprintf("%s AND pdc.project_id = $%d", query, len(args)+1)
		args = append(args, *projectID)
	}
	query += `
		GROUP BY pdc.person_key, name, username, pdc.activity_date
		ORDER BY pdc.person_key ASC, pdc.activity_date ASC
	`
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return models.CommitCalendar{}, err
	}
	defer rows.Close()

	type personData struct {
		name     string
		username string
		daily    map[int]int
		total    int
	}
	data := map[string]*personData{}
	for rows.Next() {
		var (
			personKey string
			name      string
			username  string
			date      time.Time
			commits   int
		)
		if err := rows.Scan(&personKey, &name, &username, &date, &commits); err != nil {
			return models.CommitCalendar{}, err
		}
		day := date.Day()
		entry := data[personKey]
		if entry == nil {
			entry = &personData{
				name:     name,
				username: username,
				daily:    map[int]int{},
			}
			data[personKey] = entry
		}
		entry.daily[day] += commits
		entry.total += commits
	}
	if err := rows.Err(); err != nil {
		return models.CommitCalendar{}, err
	}

	daysInMonth := time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
	days := make([]int, daysInMonth)
	for i := 0; i < daysInMonth; i++ {
		days[i] = i + 1
	}

	result := models.CommitCalendar{
		Year:  year,
		Month: month,
		Days:  days,
	}
	for personKey, entry := range data {
		result.Rows = append(result.Rows, models.CommitCalendarRow{
			PersonKey: personKey,
			Name:      entry.name,
			Username:  entry.username,
			Daily:     entry.daily,
			Total:     entry.total,
		})
	}
	sort.Slice(result.Rows, func(i, j int) bool {
		if result.Rows[i].Total == result.Rows[j].Total {
			return result.Rows[i].PersonKey < result.Rows[j].PersonKey
		}
		return result.Rows[i].Total > result.Rows[j].Total
	})
	return result, nil
}

// GetPersonProjectCalendar returns commit counts grouped by project for a person.
func (s *PostgresStore) GetPersonProjectCalendar(ctx context.Context, personKey string, year, month int) (models.ProjectCommitCalendar, error) {
	if personKey == "" {
		return models.ProjectCommitCalendar{}, errors.New("person key is required")
	}
	if year == 0 || month == 0 {
		now := time.Now()
		year = now.Year()
		month = int(now.Month())
	}
	query := `
		SELECT pdc.project_id,
		       COALESCE(pm.name, '') AS project_name,
		       pdc.activity_date,
		       SUM(pdc.commits) AS commits
		FROM person_daily_commits pdc
		LEFT JOIN project_metrics pm ON pm.project_id = pdc.project_id
		WHERE LOWER(pdc.person_key) = LOWER($1)
		  AND EXTRACT(YEAR FROM pdc.activity_date) = $2
		  AND EXTRACT(MONTH FROM pdc.activity_date) = $3
		GROUP BY pdc.project_id, COALESCE(pm.name, ''), pdc.activity_date
		ORDER BY project_name ASC, pdc.activity_date ASC
	`
	rows, err := s.db.QueryContext(ctx, query, personKey, year, month)
	if err != nil {
		return models.ProjectCommitCalendar{}, err
	}
	defer rows.Close()

	type projectData struct {
		name  string
		daily map[int]int
		total int
	}
	data := map[int]*projectData{}
	for rows.Next() {
		var (
			projectID int
			name      string
			date      time.Time
			commits   int
		)
		if err := rows.Scan(&projectID, &name, &date, &commits); err != nil {
			return models.ProjectCommitCalendar{}, err
		}
		day := date.Day()
		entry := data[projectID]
		if entry == nil {
			entry = &projectData{
				name:  name,
				daily: map[int]int{},
			}
			data[projectID] = entry
		}
		entry.daily[day] += commits
		entry.total += commits
	}
	if err := rows.Err(); err != nil {
		return models.ProjectCommitCalendar{}, err
	}

	daysInMonth := time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
	days := make([]int, daysInMonth)
	for i := 0; i < daysInMonth; i++ {
		days[i] = i + 1
	}

	result := models.ProjectCommitCalendar{
		Year:  year,
		Month: month,
		Days:  days,
		Rows:  []models.ProjectCommitRow{},
	}
	for projectID, entry := range data {
		result.Rows = append(result.Rows, models.ProjectCommitRow{
			ProjectID: projectID,
			Name:      entry.name,
			Daily:     entry.daily,
			Total:     entry.total,
		})
	}
	sort.Slice(result.Rows, func(i, j int) bool {
		if result.Rows[i].Total == result.Rows[j].Total {
			return result.Rows[i].ProjectID < result.Rows[j].ProjectID
		}
		return result.Rows[i].Total > result.Rows[j].Total
	})
	return result, nil
}

// GetJiraMatrix aggregates Jira events per person/day for a month.
func (s *PostgresStore) GetJiraMatrix(ctx context.Context, year, month int) (models.JiraMatrix, error) {
	if year == 0 || month == 0 {
		now := time.Now()
		year = now.Year()
		month = int(now.Month())
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT person_key,
		       COALESCE(person_name, '') AS name,
		       occurred_at::date AS activity_date,
		       COUNT(*) AS events
		FROM jira_activity
		WHERE EXTRACT(YEAR FROM occurred_at) = $1
		  AND EXTRACT(MONTH FROM occurred_at) = $2
		GROUP BY person_key, name, activity_date
		ORDER BY person_key ASC, activity_date ASC
	`, year, month)
	if err != nil {
		return models.JiraMatrix{}, err
	}
	defer rows.Close()

	type personData struct {
		name  string
		daily map[int]int
		total int
	}
	data := map[string]*personData{}
	for rows.Next() {
		var (
			personKey string
			name      string
			date      time.Time
			count     int
		)
		if err := rows.Scan(&personKey, &name, &date, &count); err != nil {
			return models.JiraMatrix{}, err
		}
		entry := data[personKey]
		if entry == nil {
			entry = &personData{
				name:  name,
				daily: map[int]int{},
			}
			data[personKey] = entry
		}
		day := date.Day()
		entry.daily[day] += count
		entry.total += count
	}
	if err := rows.Err(); err != nil {
		return models.JiraMatrix{}, err
	}

	daysInMonth := time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
	days := make([]int, daysInMonth)
	for i := 0; i < daysInMonth; i++ {
		days[i] = i + 1
	}

	result := models.JiraMatrix{
		Year:  year,
		Month: month,
		Days:  days,
		Rows:  []models.JiraMatrixRow{},
	}
	for personKey, entry := range data {
		result.Rows = append(result.Rows, models.JiraMatrixRow{
			PersonKey: personKey,
			Name:      entry.name,
			Daily:     entry.daily,
			Total:     entry.total,
		})
	}
	sort.Slice(result.Rows, func(i, j int) bool {
		if result.Rows[i].Total == result.Rows[j].Total {
			return result.Rows[i].PersonKey < result.Rows[j].PersonKey
		}
		return result.Rows[i].Total > result.Rows[j].Total
	})
	return result, nil
}

// ListJiraActivity returns Jira events within requested interval.
func (s *PostgresStore) ListJiraActivity(ctx context.Context, personKey string, from, to time.Time) ([]models.JiraActivityEvent, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT issue_key,
		       project_key,
		       COALESCE(epic_key, ''),
		       COALESCE(component, ''),
		       person_key,
		       COALESCE(person_name, ''),
		       activity_type,
		       occurred_at,
		       COALESCE(details, '')
		FROM jira_activity
		WHERE ($1 = '' OR LOWER(person_key) = LOWER($1))
		  AND occurred_at BETWEEN $2 AND $3
		ORDER BY occurred_at ASC, project_key ASC
	`, personKey, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []models.JiraActivityEvent
	for rows.Next() {
		var event models.JiraActivityEvent
		var epic, component, name, details string
		if err := rows.Scan(
			&event.IssueKey,
			&event.ProjectKey,
			&epic,
			&component,
			&event.PersonKey,
			&name,
			&event.ActivityType,
			&event.OccurredAt,
			&details,
		); err != nil {
			return nil, err
		}
		if epic != "" {
			event.EpicKey = epic
		}
		if component != "" {
			event.Component = component
		}
		if name != "" {
			event.PersonName = name
		}
		if details != "" {
			event.Details = details
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

// ListTeams returns all teams ordered by name.
func (s *PostgresStore) ListTeams(ctx context.Context) ([]models.Team, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, COALESCE(description, ''), updated_at
		FROM teams
		ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var teams []models.Team
	for rows.Next() {
		var team models.Team
		if err := rows.Scan(&team.ID, &team.Name, &team.Description, &team.UpdatedAt); err != nil {
			return nil, err
		}
		teams = append(teams, team)
	}
	return teams, rows.Err()
}

// CreateTeam inserts a new team record.
func (s *PostgresStore) CreateTeam(ctx context.Context, team models.Team) (models.Team, error) {
	row := s.db.QueryRowContext(ctx, `
		INSERT INTO teams (name, description, updated_at)
		VALUES ($1, NULLIF($2, ''), NOW())
		RETURNING id, name, COALESCE(description, ''), updated_at`, team.Name, team.Description)
	if err := row.Scan(&team.ID, &team.Name, &team.Description, &team.UpdatedAt); err != nil {
		return models.Team{}, err
	}
	return team, nil
}

// UpdateTeam modifies an existing team.
func (s *PostgresStore) UpdateTeam(ctx context.Context, team models.Team) (models.Team, error) {
	row := s.db.QueryRowContext(ctx, `
		UPDATE teams
		SET name = $1,
		    description = NULLIF($2, ''),
		    updated_at = NOW()
		WHERE id = $3
		RETURNING id, name, COALESCE(description, ''), updated_at`, team.Name, team.Description, team.ID)
	if err := row.Scan(&team.ID, &team.Name, &team.Description, &team.UpdatedAt); err != nil {
		return models.Team{}, err
	}
	return team, nil
}

// DeleteTeam removes a team by ID.
func (s *PostgresStore) DeleteTeam(ctx context.Context, id int) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM teams WHERE id = $1`, id)
	return err
}

// AssignTeam sets team mapping for a contributor.
func (s *PostgresStore) AssignTeam(ctx context.Context, personKey string, teamID *int) error {
	if teamID == nil {
		_, err := s.db.ExecContext(ctx, `DELETE FROM person_teams WHERE person_key = $1`, personKey)
		return err
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO person_teams (person_key, team_id, updated_at)
		VALUES ($1, $2, NOW())
		ON CONFLICT (person_key) DO UPDATE
		SET team_id = EXCLUDED.team_id,
		    updated_at = NOW()`, personKey, *teamID)
	return err
}

// SetPersonHidden stores visibility preference for a person.
func (s *PostgresStore) SetPersonHidden(ctx context.Context, personKey string, hidden bool) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO person_settings (person_key, hidden, updated_at)
		VALUES ($1, $2, NOW())
		ON CONFLICT (person_key) DO UPDATE
		SET hidden = EXCLUDED.hidden,
		    updated_at = NOW()`, personKey, hidden)
	return err
}

func parseProjectIDs(raw string) []int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	values := strings.Split(raw, ",")
	result := make([]int, 0, len(values))
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if id, err := strconv.Atoi(v); err == nil {
			result = append(result, id)
		}
	}
	return result
}

func joinProjectIDs(ids []int) string {
	if len(ids) == 0 {
		return ""
	}
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.Itoa(id)
	}
	return strings.Join(parts, ",")
}

func parseStringList(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	values := strings.Split(raw, ",")
	result := make([]string, 0, len(values))
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		result = append(result, v)
	}
	return result
}

func joinStringList(values []string) string {
	if len(values) == 0 {
		return ""
	}
	parts := make([]string, 0, len(values))
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		parts = append(parts, v)
	}
	return strings.Join(parts, ",")
}

func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

func nullString(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}

func scanPerson(rows interface {
	Scan(dest ...any) error
}) (models.PersonMetrics, error) {
	var (
		person models.PersonMetrics
		last   sql.NullTime
		email  sql.NullString
	)
	err := rows.Scan(
		&person.PersonKey,
		&person.Name,
		&person.Username,
		&person.AvatarURL,
		&email,
		&person.TotalCommits,
		&person.OpenedMergeRequests,
		&person.MergedMergeRequests,
		&person.Comments,
		&last,
	)
	if err != nil {
		return models.PersonMetrics{}, err
	}
	if email.Valid {
		person.Email = email.String
	}
	if last.Valid {
		person.LastActivity = last.Time
	}
	return person, nil
}
