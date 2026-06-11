package models

import (
	"encoding/json"
	"time"
)

// Settings describes GitLab integration parameters.
type Settings struct {
	ID                  int
	BaseURL             string
	Token               string
	GroupID             int
	ProjectIDs          []int
	LookbackDays        int
	JiraBaseURL         string
	JiraProjectKeys     []string
	JiraEmail           string
	JiraToken           string
	// JiraAuthType selects how the Jira client authenticates:
	// "cloud" (Basic email:apiToken), "pat" (Bearer token, DC/Server),
	// "basic" (Basic username:password, DC/Server). Empty = legacy heuristic.
	JiraAuthType        string
	ConfluenceBaseURL   string
	ConfluenceSpaceKeys []string
	ConfluenceEmail     string
	ConfluenceToken     string
	UpdatedAt           time.Time
}

// PersonMetrics aggregates activity for a GitLab contributor.
type PersonMetrics struct {
	PersonKey           string    `json:"personKey"`
	Name                string    `json:"name"`
	Username            string    `json:"username"`
	AvatarURL           string    `json:"avatarUrl"`
	Email               string    `json:"email,omitempty"`
	TotalCommits        int       `json:"totalCommits"`
	LinesAdded          int       `json:"linesAdded"`
	LinesRemoved        int       `json:"linesRemoved"`
	OpenedMergeRequests int       `json:"openedMergeRequests"`
	MergedMergeRequests int       `json:"mergedMergeRequests"`
	Comments            int       `json:"comments"`
	LastActivity        time.Time `json:"lastActivity"`
	Hidden              bool      `json:"hidden"`
	TeamID              *int      `json:"teamId"`
	TeamName            string    `json:"teamName,omitempty"`
}

// ProjectMetrics aggregates metrics for a GitLab project.
type ProjectMetrics struct {
	ProjectID           int       `json:"projectId"`
	Name                string    `json:"name"`
	PathWithNamespace   string    `json:"pathWithNamespace"`
	WebURL              string    `json:"webUrl"`
	TotalCommits        int       `json:"totalCommits"`
	LinesAdded          int       `json:"linesAdded"`
	LinesRemoved        int       `json:"linesRemoved"`
	OpenedMergeRequests int       `json:"openedMergeRequests"`
	MergedMergeRequests int       `json:"mergedMergeRequests"`
	LastActivity        time.Time `json:"lastActivity"`
}

// ActivityPoint is used for overview charts.
type ActivityPoint struct {
	Date          time.Time `json:"date"`
	Commits       int       `json:"commits"`
	LinesAdded    int       `json:"linesAdded"`
	LinesRemoved  int       `json:"linesRemoved"`
	MergeRequests int       `json:"mergeRequests"`
}

// PersonDailyCommit is a per-day commit count for a contributor.
type PersonDailyCommit struct {
	PersonKey    string
	ProjectID    int
	Date         time.Time
	Commits      int
	LinesAdded   int
	LinesRemoved int
}

// Overview aggregates metrics for Overview dashboard.
type Overview struct {
	Activities []ActivityPoint `json:"activities"`
	TopPeople  []PersonMetrics `json:"topPeople"`
	Summary    Summary         `json:"summary"`
}

// Summary holds aggregated KPI values for the overview cards.
type Summary struct {
	TotalCommits       int `json:"totalCommits"`
	TotalMergeRequests int `json:"totalMergeRequests"`
	ActivePeople       int `json:"activePeople"`
	ActiveProjects     int `json:"activeProjects"`
}

// SyncRun is one recorded sync attempt (status + message), used by the sync status endpoint.
type SyncRun struct {
	RanAt   time.Time `json:"ranAt"`
	Status  string    `json:"status"`
	Message string    `json:"message"`
}

// CommitCalendarRow describes commits and lines changed per day.
type CommitCalendarRow struct {
	PersonKey    string      `json:"personKey"`
	Name         string      `json:"name"`
	Username     string      `json:"username"`
	Daily        map[int]int `json:"daily"`
	DailyAdded   map[int]int `json:"dailyAdded"`
	DailyRemoved map[int]int `json:"dailyRemoved"`
	Total        int         `json:"total"`
	TotalAdded   int         `json:"totalAdded"`
	TotalRemoved int         `json:"totalRemoved"`
}

// CommitCalendar aggregates rows for a month.
type CommitCalendar struct {
	Year  int                 `json:"year"`
	Month int                 `json:"month"`
	Days  []int               `json:"days"`
	Rows  []CommitCalendarRow `json:"rows"`
}

// ProjectCommitRow describes commits per day for a project.
type ProjectCommitRow struct {
	ProjectID int         `json:"projectId"`
	Name      string      `json:"name"`
	Daily     map[int]int `json:"daily"`
	Total     int         `json:"total"`
}

// ProjectCommitCalendar aggregates per-project activity for a person.
type ProjectCommitCalendar struct {
	Year  int                `json:"year"`
	Month int                `json:"month"`
	Days  []int              `json:"days"`
	Rows  []ProjectCommitRow `json:"rows"`
}

// JiraMatrixRow aggregates Jira events for a person per day.
type JiraMatrixRow struct {
	PersonKey string      `json:"personKey"`
	Name      string      `json:"name"`
	Daily     map[int]int `json:"daily"`
	Total     int         `json:"total"`
}

// JiraMatrix groups Jira activity rows for a month.
type JiraMatrix struct {
	Year  int             `json:"year"`
	Month int             `json:"month"`
	Days  []int           `json:"days"`
	Rows  []JiraMatrixRow `json:"rows"`
}

// JiraActivityEvent represents a normalized Jira activity record.
type JiraActivityEvent struct {
	IssueKey     string    `json:"issueKey"`
	ProjectKey   string    `json:"projectKey"`
	EpicKey      string    `json:"epicKey,omitempty"`
	Component    string    `json:"component,omitempty"`
	PersonKey    string    `json:"personKey"`
	PersonName   string    `json:"personName,omitempty"`
	ActivityType string    `json:"activityType"`
	OccurredAt   time.Time `json:"occurredAt"`
	Details      string    `json:"details,omitempty"`
	// ChangeField/ChangeFrom/ChangeTo are populated only for change:* events.
	// Values come from Jira's changelog item.fromString / item.toString.
	ChangeField string `json:"changeField,omitempty"`
	ChangeFrom  string `json:"changeFrom,omitempty"`
	ChangeTo    string `json:"changeTo,omitempty"`
}

// JiraIssue is a snapshot of issue-level fields captured at sync time.
// Raw holds the unmodified Jira REST response so AI processing can use
// custom fields (sprint, story points, etc.) that vary across instances.
type JiraIssue struct {
	Key            string          `json:"key"`
	ProjectKey     string          `json:"projectKey"`
	Summary        string          `json:"summary,omitempty"`
	Description    string          `json:"description,omitempty"`
	IssueType      string          `json:"issueType,omitempty"`
	Status         string          `json:"status,omitempty"`
	StatusCategory string          `json:"statusCategory,omitempty"`
	Priority       string          `json:"priority,omitempty"`
	Resolution     string          `json:"resolution,omitempty"`
	Labels         []string        `json:"labels"`
	Components     []string        `json:"components"`
	FixVersions    []string        `json:"fixVersions"`
	AssigneeKey    string          `json:"assigneeKey,omitempty"`
	AssigneeName   string          `json:"assigneeName,omitempty"`
	ReporterKey    string          `json:"reporterKey,omitempty"`
	ReporterName   string          `json:"reporterName,omitempty"`
	ParentKey      string          `json:"parentKey,omitempty"`
	IssueCreatedAt *time.Time      `json:"issueCreatedAt,omitempty"`
	IssueUpdatedAt *time.Time      `json:"issueUpdatedAt,omitempty"`
	DueDate        string          `json:"dueDate,omitempty"`
	Raw            json.RawMessage `json:"raw,omitempty"`
	FetchedAt      time.Time       `json:"fetchedAt"`
}

// JiraActivityDay aggregates activity counts per day.
type JiraActivityDay struct {
	Date  time.Time `json:"date"`
	Count int       `json:"count"`
}

// JiraActivitySummary groups stats by different dimensions.
type JiraActivitySummary struct {
	ByDate    []JiraActivityDay `json:"byDate"`
	ByType    map[string]int    `json:"byType"`
	ByProject map[string]int    `json:"byProject"`
	Total     int               `json:"total"`
}

// JiraActivityResponse wraps Jira events with summary.
type JiraActivityResponse struct {
	Events  []JiraActivityEvent `json:"events"`
	Summary JiraActivitySummary `json:"summary"`
}

type ConfluenceActivityEvent struct {
	ContentID    string    `json:"contentId"`
	ContentType  string    `json:"contentType"`
	SpaceKey     string    `json:"spaceKey"`
	PersonKey    string    `json:"personKey"`
	PersonName   string    `json:"personName,omitempty"`
	ActivityType string    `json:"activityType"`
	OccurredAt   time.Time `json:"occurredAt"`
	Details      string    `json:"details,omitempty"`
}

type ConfluenceMatrixRow struct {
	PersonKey string      `json:"personKey"`
	Name      string      `json:"name"`
	Daily     map[int]int `json:"daily"`
	Total     int         `json:"total"`
}

type ConfluenceMatrix struct {
	Year  int                   `json:"year"`
	Month int                   `json:"month"`
	Days  []int                 `json:"days"`
	Rows  []ConfluenceMatrixRow `json:"rows"`
}

// Commit stores individual commit metadata for drill-down views.
type Commit struct {
	SHA         string    `json:"sha"`
	ProjectID   int       `json:"projectId"`
	PersonKey   string    `json:"personKey"`
	CommittedAt time.Time `json:"committedAt"`
	Title       string    `json:"title"`
	WebURL      string    `json:"webUrl"`
}

// Team represents a reference entity for grouping people.
type Team struct {
	ID          int       `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	UpdatedAt   time.Time `json:"updatedAt"`
}
