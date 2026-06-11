package store

import (
	"context"
	"time"

	"github.com/regorov/gitlab-team-insights/backend/internal/models"
)

// Store describes persistence operations for the application.
type Store interface {
	GetSettings(ctx context.Context) (models.Settings, error)
	UpsertSettings(ctx context.Context, settings models.Settings) error
	ReplaceMetrics(ctx context.Context, snapshot SyncSnapshot) error
	GetOverview(ctx context.Context, days int) (models.Overview, error)
	ListPeople(ctx context.Context) ([]models.PersonMetrics, error)
	ListProjects(ctx context.Context) ([]models.ProjectMetrics, error)
	GetLastSyncTime(ctx context.Context) (time.Time, error)
	ListSyncRuns(ctx context.Context, limit int) ([]models.SyncRun, error)
	GetLastGitLabCommitDate(ctx context.Context) (time.Time, error)
	GetLastJiraEventTime(ctx context.Context) (time.Time, error)
	GetLastConfluenceEventTime(ctx context.Context) (time.Time, error)
	RecordSync(ctx context.Context, status, message string) error
	GetCommitCalendar(ctx context.Context, year, month int, projectID *int) (models.CommitCalendar, error)
	GetPersonProjectCalendar(ctx context.Context, personKey string, year, month int) (models.ProjectCommitCalendar, error)
	GetJiraMatrix(ctx context.Context, year, month int) (models.JiraMatrix, error)
	ReplaceJiraActivity(ctx context.Context, events []models.JiraActivityEvent) error
	ListJiraActivity(ctx context.Context, personKey string, from, to time.Time) ([]models.JiraActivityEvent, error)
	ReplaceJiraIssues(ctx context.Context, issues []models.JiraIssue) error
	ListJiraIssuesByKeys(ctx context.Context, keys []string) ([]models.JiraIssue, error)
	CountJiraIssuesByProject(ctx context.Context, projectKey string) (int, error)
	ReplaceConfluenceActivity(ctx context.Context, events []models.ConfluenceActivityEvent) error
	GetConfluenceMatrix(ctx context.Context, year, month int) (models.ConfluenceMatrix, error)
	ListConfluenceActivity(ctx context.Context, from, to time.Time) ([]models.ConfluenceActivityEvent, error)
	ListTeams(ctx context.Context) ([]models.Team, error)
	CreateTeam(ctx context.Context, team models.Team) (models.Team, error)
	UpdateTeam(ctx context.Context, team models.Team) (models.Team, error)
	DeleteTeam(ctx context.Context, id int) error
	AssignTeam(ctx context.Context, personKey string, teamID *int) error
	SetPersonHidden(ctx context.Context, personKey string, hidden bool) error
	UpsertCommits(ctx context.Context, commits []models.Commit) error
	GetCommitsByPersonDay(ctx context.Context, personKey, date string, projectID *int) ([]models.Commit, error)
}

// SyncSnapshot contains aggregated information from GitLab that should be stored atomically.
type SyncSnapshot struct {
	People       []models.PersonMetrics
	Projects     []models.ProjectMetrics
	Activities   []models.ActivityPoint
	Summary      models.Summary
	DailyCommits []models.PersonDailyCommit
	Commits      []models.Commit
}
