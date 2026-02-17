package models

import "time"

// Settings describes GitLab integration parameters.
type Settings struct {
	ID           int
	BaseURL      string
	Token        string
	GroupID      int
	ProjectIDs   []int
	LookbackDays int
	UpdatedAt    time.Time
}

// PersonMetrics aggregates activity for a GitLab contributor.
type PersonMetrics struct {
	PersonKey           string    `json:"personKey"`
	Name                string    `json:"name"`
	Username            string    `json:"username"`
	AvatarURL           string    `json:"avatarUrl"`
	Email               string    `json:"email,omitempty"`
	TotalCommits        int       `json:"totalCommits"`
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
	OpenedMergeRequests int       `json:"openedMergeRequests"`
	MergedMergeRequests int       `json:"mergedMergeRequests"`
	LastActivity        time.Time `json:"lastActivity"`
}

// ActivityPoint is used for overview charts.
type ActivityPoint struct {
	Date          time.Time `json:"date"`
	Commits       int       `json:"commits"`
	MergeRequests int       `json:"mergeRequests"`
}

// PersonDailyCommit is a per-day commit count for a contributor.
type PersonDailyCommit struct {
	PersonKey string
	ProjectID int
	Date      time.Time
	Commits   int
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

// CommitCalendarRow describes commits per day.
type CommitCalendarRow struct {
	PersonKey string      `json:"personKey"`
	Name      string      `json:"name"`
	Username  string      `json:"username"`
	Daily     map[int]int `json:"daily"`
	Total     int         `json:"total"`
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

// Team represents a reference entity for grouping people.
type Team struct {
	ID          int       `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	UpdatedAt   time.Time `json:"updatedAt"`
}
