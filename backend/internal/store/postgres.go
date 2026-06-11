package store

import (
	"context"
	"database/sql"
	"encoding/json"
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
		       COALESCE(jira_auth_type, ''),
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
		jiraAuthType      string
		jiraBaseURL       string
		jiraEmail         string
		confluenceBaseURL string
		confluenceEmail   string
		confluenceToken   string
	)
	if err := row.Scan(&record.ID, &record.BaseURL, &token, &rawIDs, &record.LookbackDays, &record.GroupID, &record.UpdatedAt, &jiraBaseURL, &rawJiraKeys, &jiraEmail, &jiraToken, &jiraAuthType, &confluenceBaseURL, &rawConfluenceKeys, &confluenceEmail, &confluenceToken); err != nil {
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
	record.JiraAuthType = jiraAuthType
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
		INSERT INTO settings (id, base_url, token, project_ids, lookback_days, group_id, jira_base_url, jira_project_keys, jira_email, jira_token, jira_auth_type, confluence_base_url, confluence_space_keys, confluence_email, confluence_token, updated_at)
		VALUES (1, $1, NULLIF($2, ''), $3, $4, NULLIF($5, 0), NULLIF($6, ''), $7, NULLIF($8, ''), NULLIF($9, ''), NULLIF($10, ''), NULLIF($11, ''), $12, NULLIF($13, ''), NULLIF($14, ''), NOW())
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
		    jira_auth_type = EXCLUDED.jira_auth_type,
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
		settings.JiraAuthType,
		settings.ConfluenceBaseURL,
		joinStringList(settings.ConfluenceSpaceKeys),
		settings.ConfluenceEmail,
		settings.ConfluenceToken,
	)
	return err
}

// ReplaceMetrics incrementally upserts GitLab metrics.
// person_daily_commits is the source of truth: new rows are inserted, existing rows updated.
// people_metrics and project_metrics totals are recomputed from person_daily_commits so that
// historical data is preserved across incremental syncs.
func (s *PostgresStore) ReplaceMetrics(ctx context.Context, snapshot SyncSnapshot) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// 1. Upsert person_daily_commits — source of truth for commit/lines history.
	if len(snapshot.DailyCommits) > 0 {
		stmt, err := tx.PrepareContext(ctx, `
			INSERT INTO person_daily_commits (person_key, activity_date, project_id, commits, lines_added, lines_removed)
			VALUES ($1,$2,$3,$4,$5,$6)
			ON CONFLICT (person_key, activity_date, project_id) DO UPDATE SET
				commits       = EXCLUDED.commits,
				lines_added   = EXCLUDED.lines_added,
				lines_removed = EXCLUDED.lines_removed
		`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, entry := range snapshot.DailyCommits {
			if _, err := stmt.ExecContext(ctx,
				entry.PersonKey, entry.Date, entry.ProjectID,
				entry.Commits, entry.LinesAdded, entry.LinesRemoved,
			); err != nil {
				return err
			}
		}
	}

	// 2. Rebuild daily_activity from person_daily_commits (commits+lines) and snapshot (MRs).
	if _, err := tx.ExecContext(ctx, `DELETE FROM daily_activity`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO daily_activity (activity_date, commits, lines_added, lines_removed, merge_requests)
		SELECT activity_date, SUM(commits), SUM(lines_added), SUM(lines_removed), 0
		FROM person_daily_commits
		GROUP BY activity_date
	`); err != nil {
		return err
	}
	if len(snapshot.Activities) > 0 {
		mrStmt, err := tx.PrepareContext(ctx, `
			INSERT INTO daily_activity (activity_date, commits, lines_added, lines_removed, merge_requests)
			VALUES ($1, 0, 0, 0, $2)
			ON CONFLICT (activity_date) DO UPDATE SET merge_requests = EXCLUDED.merge_requests
		`)
		if err != nil {
			return err
		}
		defer mrStmt.Close()
		for _, a := range snapshot.Activities {
			if a.MergeRequests > 0 {
				if _, err := mrStmt.ExecContext(ctx, a.Date, a.MergeRequests); err != nil {
					return err
				}
			}
		}
	}

	// 3. Upsert people_metrics — totals computed from person_daily_commits; metadata from snapshot.
	if len(snapshot.People) > 0 {
		stmt, err := tx.PrepareContext(ctx, `
			INSERT INTO people_metrics (
				person_key, name, username, avatar_url, email,
				total_commits, lines_added, lines_removed,
				opened_merge_requests, merged_merge_requests, comments, last_activity
			)
			SELECT $1, $2, $3, $4, $5,
				COALESCE(agg.total_commits, 0),
				COALESCE(agg.lines_added, 0),
				COALESCE(agg.lines_removed, 0),
				$6, $7, $8,
				GREATEST(agg.last_activity, $9::timestamptz)
			FROM (SELECT 1) AS _
			LEFT JOIN (
				SELECT SUM(commits)::int      AS total_commits,
				       SUM(lines_added)::int  AS lines_added,
				       SUM(lines_removed)::int AS lines_removed,
				       MAX(activity_date)::timestamptz AS last_activity
				FROM person_daily_commits WHERE person_key = $1
			) agg ON TRUE
			ON CONFLICT (person_key) DO UPDATE SET
				name                 = EXCLUDED.name,
				username             = EXCLUDED.username,
				avatar_url           = EXCLUDED.avatar_url,
				email                = COALESCE(EXCLUDED.email, people_metrics.email),
				total_commits        = EXCLUDED.total_commits,
				lines_added          = EXCLUDED.lines_added,
				lines_removed        = EXCLUDED.lines_removed,
				opened_merge_requests = EXCLUDED.opened_merge_requests,
				merged_merge_requests = EXCLUDED.merged_merge_requests,
				comments             = EXCLUDED.comments,
				last_activity        = EXCLUDED.last_activity
		`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, p := range snapshot.People {
			if _, err := stmt.ExecContext(ctx,
				p.PersonKey, p.Name, p.Username, p.AvatarURL, nullString(p.Email),
				p.OpenedMergeRequests, p.MergedMergeRequests, p.Comments,
				nullTime(p.LastActivity),
			); err != nil {
				return err
			}
		}
	}

	// 4. Upsert project_metrics — totals from person_daily_commits; metadata from snapshot.
	if len(snapshot.Projects) > 0 {
		stmt, err := tx.PrepareContext(ctx, `
			INSERT INTO project_metrics (
				project_id, name, path_with_namespace, web_url,
				total_commits, lines_added, lines_removed,
				opened_merge_requests, merged_merge_requests, last_activity
			)
			SELECT $1, $2, $3, $4,
				COALESCE(agg.total_commits, 0),
				COALESCE(agg.lines_added, 0),
				COALESCE(agg.lines_removed, 0),
				$5, $6,
				GREATEST(agg.last_activity, $7::timestamptz)
			FROM (SELECT 1) AS _
			LEFT JOIN (
				SELECT SUM(commits)::int      AS total_commits,
				       SUM(lines_added)::int  AS lines_added,
				       SUM(lines_removed)::int AS lines_removed,
				       MAX(activity_date)::timestamptz AS last_activity
				FROM person_daily_commits WHERE project_id = $1
			) agg ON TRUE
			ON CONFLICT (project_id) DO UPDATE SET
				name                 = EXCLUDED.name,
				path_with_namespace  = EXCLUDED.path_with_namespace,
				web_url              = EXCLUDED.web_url,
				total_commits        = EXCLUDED.total_commits,
				lines_added          = EXCLUDED.lines_added,
				lines_removed        = EXCLUDED.lines_removed,
				opened_merge_requests = EXCLUDED.opened_merge_requests,
				merged_merge_requests = EXCLUDED.merged_merge_requests,
				last_activity        = EXCLUDED.last_activity
		`)
		if err != nil {
			return err
		}
		defer stmt.Close()
		for _, p := range snapshot.Projects {
			if _, err := stmt.ExecContext(ctx,
				p.ProjectID, p.Name, p.PathWithNamespace, p.WebURL,
				p.OpenedMergeRequests, p.MergedMergeRequests,
				nullTime(p.LastActivity),
			); err != nil {
				return err
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return err
	}
	return s.UpsertCommits(ctx, snapshot.Commits)
}

// ReplaceJiraActivity upserts Jira events, ignoring duplicates.
func (s *PostgresStore) ReplaceJiraActivity(ctx context.Context, events []models.JiraActivityEvent) error {
	if len(events) == 0 {
		return nil
	}
	stmt, err := s.db.PrepareContext(ctx, `
		INSERT INTO jira_activity (
			issue_key, project_key, epic_key, component, person_key, person_name,
			activity_type, occurred_at, details, change_field, change_from, change_to
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		ON CONFLICT (
			issue_key,
			person_key,
			activity_type,
			occurred_at,
			LEFT(COALESCE(details, ''), 64),
			md5(COALESCE(details, ''))
		) DO UPDATE SET
			change_field = EXCLUDED.change_field,
			change_from = EXCLUDED.change_from,
			change_to = EXCLUDED.change_to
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
			nullString(event.ChangeField),
			nullString(event.ChangeFrom),
			nullString(event.ChangeTo),
		); err != nil {
			return err
		}
	}
	return nil
}

// ReplaceJiraIssues upserts Jira issue snapshots keyed by issue_key.
func (s *PostgresStore) ReplaceJiraIssues(ctx context.Context, issues []models.JiraIssue) error {
	if len(issues) == 0 {
		return nil
	}
	stmt, err := s.db.PrepareContext(ctx, `
		INSERT INTO jira_issues (
			issue_key, project_key, summary, description, issue_type, status, status_category,
			priority, resolution, labels, components, fix_versions,
			assignee_key, assignee_name, reporter_key, reporter_name,
			parent_key, issue_created_at, issue_updated_at, due_date,
			raw_json, fetched_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::jsonb,$11::jsonb,$12::jsonb,$13,$14,$15,$16,$17,$18,$19,$20,$21::jsonb,$22)
		ON CONFLICT (issue_key) DO UPDATE SET
			project_key = EXCLUDED.project_key,
			summary = EXCLUDED.summary,
			description = EXCLUDED.description,
			issue_type = EXCLUDED.issue_type,
			status = EXCLUDED.status,
			status_category = EXCLUDED.status_category,
			priority = EXCLUDED.priority,
			resolution = EXCLUDED.resolution,
			labels = EXCLUDED.labels,
			components = EXCLUDED.components,
			fix_versions = EXCLUDED.fix_versions,
			assignee_key = EXCLUDED.assignee_key,
			assignee_name = EXCLUDED.assignee_name,
			reporter_key = EXCLUDED.reporter_key,
			reporter_name = EXCLUDED.reporter_name,
			parent_key = EXCLUDED.parent_key,
			issue_created_at = EXCLUDED.issue_created_at,
			issue_updated_at = EXCLUDED.issue_updated_at,
			due_date = EXCLUDED.due_date,
			raw_json = EXCLUDED.raw_json,
			fetched_at = EXCLUDED.fetched_at
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, issue := range issues {
		labels, err := jsonArray(issue.Labels)
		if err != nil {
			return err
		}
		components, err := jsonArray(issue.Components)
		if err != nil {
			return err
		}
		fixVersions, err := jsonArray(issue.FixVersions)
		if err != nil {
			return err
		}
		var dueDate any
		if issue.DueDate != "" {
			if t, err := time.Parse("2006-01-02", issue.DueDate); err == nil {
				dueDate = t
			}
		}
		var raw []byte = issue.Raw
		if len(raw) == 0 {
			raw = []byte("{}")
		}
		var createdAt, updatedAt any
		if issue.IssueCreatedAt != nil {
			createdAt = *issue.IssueCreatedAt
		}
		if issue.IssueUpdatedAt != nil {
			updatedAt = *issue.IssueUpdatedAt
		}
		fetchedAt := issue.FetchedAt
		if fetchedAt.IsZero() {
			fetchedAt = time.Now().UTC()
		}
		if _, err := stmt.ExecContext(ctx,
			issue.Key,
			issue.ProjectKey,
			nullString(issue.Summary),
			nullString(issue.Description),
			nullString(issue.IssueType),
			nullString(issue.Status),
			nullString(issue.StatusCategory),
			nullString(issue.Priority),
			nullString(issue.Resolution),
			string(labels),
			string(components),
			string(fixVersions),
			nullString(issue.AssigneeKey),
			nullString(issue.AssigneeName),
			nullString(issue.ReporterKey),
			nullString(issue.ReporterName),
			nullString(issue.ParentKey),
			createdAt,
			updatedAt,
			dueDate,
			string(raw),
			fetchedAt,
		); err != nil {
			return err
		}
	}
	return nil
}

// ListJiraIssuesByKeys returns issue snapshots for the given keys (deduped). Empty input returns nil.
func (s *PostgresStore) ListJiraIssuesByKeys(ctx context.Context, keys []string) ([]models.JiraIssue, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	placeholders := make([]string, 0, len(keys))
	args := make([]any, 0, len(keys))
	for i, k := range keys {
		placeholders = append(placeholders, fmt.Sprintf("$%d", i+1))
		args = append(args, k)
	}
	query := fmt.Sprintf(`
		SELECT issue_key, project_key,
		       COALESCE(summary, ''),
		       COALESCE(description, ''),
		       COALESCE(issue_type, ''),
		       COALESCE(status, ''),
		       COALESCE(status_category, ''),
		       COALESCE(priority, ''),
		       COALESCE(resolution, ''),
		       labels::text, components::text, fix_versions::text,
		       COALESCE(assignee_key, ''), COALESCE(assignee_name, ''),
		       COALESCE(reporter_key, ''), COALESCE(reporter_name, ''),
		       COALESCE(parent_key, ''),
		       issue_created_at, issue_updated_at, due_date,
		       raw_json::text, fetched_at
		FROM jira_issues
		WHERE issue_key IN (%s)
		ORDER BY issue_created_at NULLS LAST, issue_key
	`, strings.Join(placeholders, ","))
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var issues []models.JiraIssue
	for rows.Next() {
		var (
			issue                                      models.JiraIssue
			labelsTxt, componentsTxt, fixVersionsTxt   string
			rawTxt                                     string
			createdAt, updatedAt                       sql.NullTime
			dueDate                                    sql.NullTime
		)
		if err := rows.Scan(
			&issue.Key, &issue.ProjectKey,
			&issue.Summary,
			&issue.Description,
			&issue.IssueType,
			&issue.Status,
			&issue.StatusCategory,
			&issue.Priority,
			&issue.Resolution,
			&labelsTxt, &componentsTxt, &fixVersionsTxt,
			&issue.AssigneeKey, &issue.AssigneeName,
			&issue.ReporterKey, &issue.ReporterName,
			&issue.ParentKey,
			&createdAt, &updatedAt, &dueDate,
			&rawTxt, &issue.FetchedAt,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(labelsTxt), &issue.Labels)
		_ = json.Unmarshal([]byte(componentsTxt), &issue.Components)
		_ = json.Unmarshal([]byte(fixVersionsTxt), &issue.FixVersions)
		if issue.Labels == nil {
			issue.Labels = []string{}
		}
		if issue.Components == nil {
			issue.Components = []string{}
		}
		if issue.FixVersions == nil {
			issue.FixVersions = []string{}
		}
		if createdAt.Valid {
			t := createdAt.Time
			issue.IssueCreatedAt = &t
		}
		if updatedAt.Valid {
			t := updatedAt.Time
			issue.IssueUpdatedAt = &t
		}
		if dueDate.Valid {
			issue.DueDate = dueDate.Time.Format("2006-01-02")
		}
		issue.Raw = json.RawMessage(rawTxt)
		issues = append(issues, issue)
	}
	return issues, rows.Err()
}

// CountJiraIssuesByProject returns the number of jira_issues rows for a project.
func (s *PostgresStore) CountJiraIssuesByProject(ctx context.Context, projectKey string) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM jira_issues WHERE project_key = $1`,
		projectKey,
	).Scan(&count)
	return count, err
}

func jsonArray(values []string) ([]byte, error) {
	if values == nil {
		values = []string{}
	}
	return json.Marshal(values)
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
		SELECT activity_date, commits, lines_added, lines_removed, merge_requests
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
		if err := rows.Scan(&activity.Date, &activity.Commits, &activity.LinesAdded, &activity.LinesRemoved, &activity.MergeRequests); err != nil {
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
		SELECT person_key, name, username, avatar_url, email, total_commits, lines_added, lines_removed, opened_merge_requests, merged_merge_requests, comments, last_activity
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
		       pm.lines_added,
		       pm.lines_removed,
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
			&person.LinesAdded,
			&person.LinesRemoved,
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
		SELECT project_id, name, path_with_namespace, web_url, total_commits, lines_added, lines_removed, opened_merge_requests, merged_merge_requests, last_activity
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
			&project.LinesAdded,
			&project.LinesRemoved,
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

// ListSyncRuns returns the most recent sync runs, newest first.
func (s *PostgresStore) ListSyncRuns(ctx context.Context, limit int) ([]models.SyncRun, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT ran_at, status, COALESCE(message, '')
		FROM sync_runs
		ORDER BY ran_at DESC
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	runs := make([]models.SyncRun, 0, limit)
	for rows.Next() {
		var run models.SyncRun
		if err := rows.Scan(&run.RanAt, &run.Status, &run.Message); err != nil {
			return nil, err
		}
		runs = append(runs, run)
	}
	return runs, rows.Err()
}

// GetLastGitLabCommitDate returns the most recent activity_date in person_daily_commits.
// All watermark queries ignore timestamps in the future. A single record dated
// ahead of now (e.g. a worklog logged for a future date, or a commit with a
// skewed committer date) would otherwise become the incremental watermark and
// freeze syncing: the next query asks for activity "since the future" and gets
// nothing back, permanently.
func (s *PostgresStore) GetLastGitLabCommitDate(ctx context.Context) (time.Time, error) {
	var ts time.Time
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(activity_date), 'epoch') FROM person_daily_commits WHERE activity_date <= now()`).Scan(&ts)
	if err != nil {
		return time.Time{}, err
	}
	return ts, nil
}

// GetLastJiraEventTime returns the occurred_at of the most recent Jira event stored (excluding future-dated ones).
func (s *PostgresStore) GetLastJiraEventTime(ctx context.Context) (time.Time, error) {
	var ts time.Time
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(occurred_at), 'epoch') FROM jira_activity WHERE occurred_at <= now()`).Scan(&ts)
	if err != nil {
		return time.Time{}, err
	}
	return ts, nil
}

// GetLastConfluenceEventTime returns the occurred_at of the most recent Confluence event stored (excluding future-dated ones).
func (s *PostgresStore) GetLastConfluenceEventTime(ctx context.Context) (time.Time, error) {
	var ts time.Time
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(occurred_at), 'epoch') FROM confluence_activity WHERE occurred_at <= now()`).Scan(&ts)
	if err != nil {
		return time.Time{}, err
	}
	return ts, nil
}

// RecordSync stores information about a sync run.
func (s *PostgresStore) RecordSync(ctx context.Context, status, message string) error {
	// Error messages can carry a full HTML error page (e.g. a Jira 401); cap the
	// stored text so sync_runs stays readable and small.
	const maxMessageLen = 2000
	if len(message) > maxMessageLen {
		message = message[:maxMessageLen] + "… (truncated)"
	}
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
		       SUM(pdc.commits)       AS commits,
		       SUM(pdc.lines_added)   AS lines_added,
		       SUM(pdc.lines_removed) AS lines_removed
		FROM person_daily_commits pdc
		LEFT JOIN people_metrics pm ON pm.person_key = pdc.person_key
		WHERE EXTRACT(YEAR FROM pdc.activity_date) = $1
		  AND EXTRACT(MONTH FROM pdc.activity_date) = $2
	`
	args := []any{year, month}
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
		name         string
		username     string
		daily        map[int]int
		dailyAdded   map[int]int
		dailyRemoved map[int]int
		total        int
		totalAdded   int
		totalRemoved int
	}
	data := map[string]*personData{}
	for rows.Next() {
		var (
			personKey    string
			name         string
			username     string
			date         time.Time
			commits      int
			linesAdded   int
			linesRemoved int
		)
		if err := rows.Scan(&personKey, &name, &username, &date, &commits, &linesAdded, &linesRemoved); err != nil {
			return models.CommitCalendar{}, err
		}
		day := date.Day()
		entry := data[personKey]
		if entry == nil {
			entry = &personData{
				name:         name,
				username:     username,
				daily:        map[int]int{},
				dailyAdded:   map[int]int{},
				dailyRemoved: map[int]int{},
			}
			data[personKey] = entry
		}
		entry.daily[day] += commits
		entry.dailyAdded[day] += linesAdded
		entry.dailyRemoved[day] += linesRemoved
		entry.total += commits
		entry.totalAdded += linesAdded
		entry.totalRemoved += linesRemoved
	}
	if err := rows.Err(); err != nil {
		return models.CommitCalendar{}, err
	}

	daysInMonth := time.Date(year, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
	days := make([]int, daysInMonth)
	for i := range daysInMonth {
		days[i] = i + 1
	}

	result := models.CommitCalendar{
		Year:  year,
		Month: month,
		Days:  days,
	}
	for personKey, entry := range data {
		result.Rows = append(result.Rows, models.CommitCalendarRow{
			PersonKey:    personKey,
			Name:         entry.name,
			Username:     entry.username,
			Daily:        entry.daily,
			DailyAdded:   entry.dailyAdded,
			DailyRemoved: entry.dailyRemoved,
			Total:        entry.total,
			TotalAdded:   entry.totalAdded,
			TotalRemoved: entry.totalRemoved,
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
		       COALESCE(details, ''),
		       COALESCE(change_field, ''),
		       COALESCE(change_from, ''),
		       COALESCE(change_to, '')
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
		var epic, component, name, details, changeField, changeFrom, changeTo string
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
			&changeField,
			&changeFrom,
			&changeTo,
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
		if changeField != "" {
			event.ChangeField = changeField
		}
		if changeFrom != "" {
			event.ChangeFrom = changeFrom
		}
		if changeTo != "" {
			event.ChangeTo = changeTo
		}
		events = append(events, event)
	}
	return events, rows.Err()
}

// ListConfluenceActivity returns Confluence events within the requested interval.
func (s *PostgresStore) ListConfluenceActivity(ctx context.Context, from, to time.Time) ([]models.ConfluenceActivityEvent, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT content_id,
		       COALESCE(content_type, ''),
		       COALESCE(space_key, ''),
		       person_key,
		       COALESCE(person_name, ''),
		       activity_type,
		       occurred_at,
		       COALESCE(details, '')
		FROM confluence_activity
		WHERE occurred_at BETWEEN $1 AND $2
		ORDER BY occurred_at ASC, space_key ASC
	`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []models.ConfluenceActivityEvent
	for rows.Next() {
		var event models.ConfluenceActivityEvent
		var name, details string
		if err := rows.Scan(
			&event.ContentID,
			&event.ContentType,
			&event.SpaceKey,
			&event.PersonKey,
			&name,
			&event.ActivityType,
			&event.OccurredAt,
			&details,
		); err != nil {
			return nil, err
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

// UpsertCommits inserts or replaces individual commit records.
func (s *PostgresStore) UpsertCommits(ctx context.Context, commits []models.Commit) error {
	if len(commits) == 0 {
		return nil
	}
	for _, c := range commits {
		_, err := s.db.ExecContext(ctx, `
			INSERT INTO commits (sha, project_id, person_key, committed_at, title, web_url)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (sha, project_id) DO UPDATE
			SET person_key   = EXCLUDED.person_key,
			    committed_at = EXCLUDED.committed_at,
			    title        = EXCLUDED.title,
			    web_url      = EXCLUDED.web_url`,
			c.SHA, c.ProjectID, c.PersonKey, c.CommittedAt, c.Title, c.WebURL)
		if err != nil {
			return err
		}
	}
	return nil
}

// GetCommitsByPersonDay returns commits for a person on a given date (YYYY-MM-DD), optionally filtered by project.
func (s *PostgresStore) GetCommitsByPersonDay(ctx context.Context, personKey, date string, projectID *int) ([]models.Commit, error) {
	query := `
		SELECT sha, project_id, person_key, committed_at, title, web_url
		FROM commits
		WHERE person_key = $1
		  AND committed_at::date = $2::date
	`
	args := []any{personKey, date}
	if projectID != nil && *projectID > 0 {
		query += fmt.Sprintf(" AND project_id = $%d", len(args)+1)
		args = append(args, *projectID)
	}
	query += " ORDER BY committed_at ASC"

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var result []models.Commit
	for rows.Next() {
		var c models.Commit
		if err := rows.Scan(&c.SHA, &c.ProjectID, &c.PersonKey, &c.CommittedAt, &c.Title, &c.WebURL); err != nil {
			return nil, err
		}
		result = append(result, c)
	}
	return result, rows.Err()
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
		&person.LinesAdded,
		&person.LinesRemoved,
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
