package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"time"

	"github.com/regorov/gitlab-team-insights/backend/internal/config"
	confluenceclient "github.com/regorov/gitlab-team-insights/backend/internal/confluence"
	gitlabclient "github.com/regorov/gitlab-team-insights/backend/internal/gitlab"
	jiraclient "github.com/regorov/gitlab-team-insights/backend/internal/jira"
	"github.com/regorov/gitlab-team-insights/backend/internal/models"
	"github.com/regorov/gitlab-team-insights/backend/internal/store"
	"github.com/xanzy/go-gitlab"
)

// SyncService pulls data from GitLab and stores aggregated metrics.
type SyncService struct {
	cfg    config.Config
	store  store.Store
	logger *slog.Logger
}

// NewSyncService creates a service bound to the store.
func NewSyncService(cfg config.Config, st store.Store, logger *slog.Logger) *SyncService {
	if logger == nil {
		logger = slog.Default()
	}
	return &SyncService{
		cfg:    cfg,
		store:  st,
		logger: logger,
	}
}

// Run executes synchronization immediately.
func (s *SyncService) Run(ctx context.Context) error {
	if err := s.RunGitLab(ctx); err != nil {
		return err
	}
	if err := s.RunJira(ctx); err != nil {
		return err
	}
	if err := s.RunConfluence(ctx); err != nil {
		return err
	}
	return nil
}

// RunGitLab triggers GitLab synchronization only.
func (s *SyncService) RunGitLab(ctx context.Context) error {
	settings, err := s.store.GetSettings(ctx)
	if err != nil {
		return err
	}
	if settings.Token == "" {
		return errors.New("gitlab token is not configured")
	}
	baseURL := settings.BaseURL
	if baseURL == "" {
		baseURL = s.cfg.DefaultGitLabBaseURL
	}
	client, err := gitlabclient.New(settings.Token, baseURL, s.cfg.GitLabRequestTimeout)
	if err != nil {
		return err
	}

	projectIDs := settings.ProjectIDs
	if settings.GroupID > 0 {
		projectIDs, err = client.ListGroupProjects(ctx, settings.GroupID)
		if err != nil {
			return err
		}
		if len(projectIDs) == 0 {
			return fmt.Errorf("group %d has no accessible projects", settings.GroupID)
		}
	}

	if len(projectIDs) == 0 {
		return errors.New("no project IDs configured or discovered")
	}

	until := time.Now().UTC()
	since := syncStartDate(until)

	s.logger.Info("gitlab sync started", "projects", len(projectIDs), "since", since, "until", until)

	snapshot, err := s.collect(ctx, client, projectIDs, since, until)
	if err != nil {
		_ = s.store.RecordSync(ctx, "error", err.Error())
		return err
	}

	if err := s.store.ReplaceMetrics(ctx, snapshot); err != nil {
		_ = s.store.RecordSync(ctx, "error", err.Error())
		return err
	}

	if err := s.store.RecordSync(ctx, "success", fmt.Sprintf("synced %d projects", len(projectIDs))); err != nil {
		s.logger.Warn("record sync failed", "err", err)
	}

	s.logger.Info("gitlab sync finished")
	return nil
}

// RunJira triggers Jira synchronization only.
func (s *SyncService) RunJira(ctx context.Context) error {
	s.logger.Info("RunJira called")
	settings, err := s.store.GetSettings(ctx)
	if err != nil {
		s.logger.Error("RunJira: failed to get settings", "err", err)
		return err
	}
	s.logger.Info("RunJira: settings loaded", "jira_base_url", settings.JiraBaseURL, "jira_email", settings.JiraEmail, "has_token", settings.JiraToken != "", "project_keys", settings.JiraProjectKeys)
	if err := s.syncJira(ctx, settings); err != nil {
		_ = s.store.RecordSync(ctx, "jira-error", err.Error())
		return err
	}
	return nil
}

func (s *SyncService) syncJira(ctx context.Context, settings models.Settings) error {
	if settings.JiraBaseURL == "" || len(settings.JiraProjectKeys) == 0 || settings.JiraToken == "" {
		s.logger.Info("jira sync skipped; configuration incomplete", "base_url", settings.JiraBaseURL, "project_keys", settings.JiraProjectKeys, "has_token", settings.JiraToken != "")
		return nil
	}
	client, err := jiraclient.New(settings.JiraBaseURL, settings.JiraEmail, settings.JiraToken, s.cfg.JiraRequestTimeout)
	if err != nil {
		return err
	}

	start, err := s.lastJiraSince(ctx)
	if err != nil {
		return err
	}
	s.logger.Info("jira sync started", "base_url", settings.JiraBaseURL, "projects", settings.JiraProjectKeys, "since", start)
	events, err := client.FetchActivity(ctx, settings.JiraProjectKeys, start)
	if err != nil {
		return err
	}
	s.logger.Info("jira fetch complete", "events", len(events))
	if err := s.store.ReplaceJiraActivity(ctx, events); err != nil {
		return err
	}
	if err := s.store.RecordSync(ctx, "jira-success", fmt.Sprintf("jira events %d", len(events))); err != nil {
		s.logger.Warn("record jira sync failed", "err", err)
	}
	s.logger.Info("jira sync finished", "events", len(events))
	return nil
}

func (s *SyncService) RunConfluence(ctx context.Context) error {
	settings, err := s.store.GetSettings(ctx)
	if err != nil {
		return err
	}
	if err := s.syncConfluence(ctx, settings); err != nil {
		_ = s.store.RecordSync(ctx, "confluence-error", err.Error())
		return err
	}
	return nil
}

func (s *SyncService) syncConfluence(ctx context.Context, settings models.Settings) error {
	if settings.ConfluenceBaseURL == "" || len(settings.ConfluenceSpaceKeys) == 0 || settings.ConfluenceToken == "" {
		s.logger.Info("confluence sync skipped; configuration incomplete")
		return nil
	}
	client, err := confluenceclient.New(settings.ConfluenceBaseURL, settings.ConfluenceEmail, settings.ConfluenceToken, s.cfg.ConfluenceRequestTimeout)
	if err != nil {
		return err
	}
	start, err := s.lastConfluenceSince(ctx)
	if err != nil {
		return err
	}
	s.logger.Info("confluence sync started", "base_url", settings.ConfluenceBaseURL, "spaces", settings.ConfluenceSpaceKeys, "since", start)
	events, err := client.FetchActivity(ctx, settings.ConfluenceSpaceKeys, start, s.logger)
	if err != nil {
		return err
	}
	if err := s.store.ReplaceConfluenceActivity(ctx, events); err != nil {
		return err
	}
	if err := s.store.RecordSync(ctx, "confluence-success", fmt.Sprintf("confluence events %d", len(events))); err != nil {
		s.logger.Warn("record confluence sync failed", "err", err)
	}
	s.logger.Info("confluence sync finished", "events", len(events))
	return nil
}

// lastJiraSince returns the incremental start time for Jira sync:
// the occurred_at of the latest stored event, or the default start date on first run.
func (s *SyncService) lastJiraSince(ctx context.Context) (time.Time, error) {
	last, err := s.store.GetLastJiraEventTime(ctx)
	if err != nil {
		return time.Time{}, err
	}
	if !last.IsZero() {
		return last, nil
	}
	return syncStartDate(time.Now().UTC()), nil
}

// lastConfluenceSince returns the incremental start time for Confluence sync:
// the occurred_at of the latest stored event, or the default start date on first run.
func (s *SyncService) lastConfluenceSince(ctx context.Context) (time.Time, error) {
	last, err := s.store.GetLastConfluenceEventTime(ctx)
	if err != nil {
		return time.Time{}, err
	}
	if !last.IsZero() {
		return last, nil
	}
	return syncStartDate(time.Now().UTC()), nil
}

func syncStartDate(now time.Time) time.Time {
	start := time.Date(2025, time.October, 1, 0, 0, 0, 0, time.UTC)
	if start.After(now) {
		return now
	}
	return start
}

func (s *SyncService) collect(ctx context.Context, client *gitlabclient.Client, projectIDs []int, since, until time.Time) (store.SyncSnapshot, error) {
	persons := map[string]models.PersonMetrics{}
	projects := map[int]models.ProjectMetrics{}
	activities := map[string]models.ActivityPoint{}
	dailyCommits := map[int]map[string]map[string]int{}

	for _, projectID := range projectIDs {
		project, err := client.FetchProject(ctx, projectID)
		if err != nil {
			if isNotFound(err) {
				s.logger.Warn("project not found in gitlab", "project_id", projectID)
				continue
			}
			return store.SyncSnapshot{}, err
		}
		projectMetrics := projects[projectID]
		projectMetrics.ProjectID = projectID
		if project != nil {
			projectMetrics.Name = project.Name
			projectMetrics.PathWithNamespace = project.PathWithNamespace
			projectMetrics.WebURL = project.WebURL
		}

		commits, err := client.ListCommits(ctx, projectID, since, until)
		if err != nil {
			if isNotFound(err) {
				s.logger.Warn("project commits not available", "project_id", projectID)
				continue
			}
			return store.SyncSnapshot{}, err
		}
		for _, commit := range commits {
			projectMetrics.TotalCommits++
			commitTime := until
			if commit.CommittedDate != nil {
				commitTime = commit.CommittedDate.UTC()
			}
			if commitTime.After(projectMetrics.LastActivity) {
				projectMetrics.LastActivity = commitTime
			}
			dateKey := commitTime.Format("2006-01-02")
			activity := activities[dateKey]
			activity.Date = truncateDay(commitTime)
			activity.Commits++
			activities[dateKey] = activity

			key := commit.AuthorEmail
			if key == "" {
				key = commit.AuthorName
			}
			if key == "" {
				key = fmt.Sprintf("commit-%s", commit.ID)
			}
			record := persons[key]
			record.PersonKey = key
			if record.Name == "" {
				record.Name = commit.AuthorName
			}
			if record.Username == "" {
				record.Username = commit.AuthorEmail
			}
			if record.Email == "" && commit.AuthorEmail != "" {
				record.Email = commit.AuthorEmail
			}
			record.TotalCommits++
			if commitTime.After(record.LastActivity) {
				record.LastActivity = commitTime
			}
			persons[key] = record

			projectDaily := dailyCommits[projectID]
			if projectDaily == nil {
				projectDaily = map[string]map[string]int{}
				dailyCommits[projectID] = projectDaily
			}
			personDaily := projectDaily[key]
			if personDaily == nil {
				personDaily = map[string]int{}
				projectDaily[key] = personDaily
			}
			personDaily[dateKey]++
		}

		mrs, err := client.ListMergeRequests(ctx, projectID, since, until)
		if err != nil {
			if isNotFound(err) {
				s.logger.Warn("project merge requests not available", "project_id", projectID)
				continue
			}
			return store.SyncSnapshot{}, err
		}
		for _, mr := range mrs {
			projectMetrics.OpenedMergeRequests++
			if mr.MergedAt != nil && !mr.MergedAt.IsZero() {
				projectMetrics.MergedMergeRequests++
			}
			if mr.UpdatedAt != nil && mr.UpdatedAt.After(projectMetrics.LastActivity) {
				projectMetrics.LastActivity = mr.UpdatedAt.UTC()
			}
			if mr.CreatedAt != nil {
				created := mr.CreatedAt.UTC()
				dateKey := created.Format("2006-01-02")
				activity := activities[dateKey]
				activity.Date = truncateDay(created)
				activity.MergeRequests++
				activities[dateKey] = activity
			}
			if mr.Author != nil {
				key := fmt.Sprintf("user-%d", mr.Author.ID)
				record := persons[key]
				record.PersonKey = key
				if record.Name == "" {
					record.Name = mr.Author.Name
				}
				if record.Username == "" {
					record.Username = mr.Author.Username
				}
				if record.AvatarURL == "" {
					record.AvatarURL = mr.Author.AvatarURL
				}
				record.OpenedMergeRequests++
				if mr.MergedAt != nil && !mr.MergedAt.IsZero() {
					record.MergedMergeRequests++
				}
				record.Comments += mr.UserNotesCount
				if mr.UpdatedAt != nil && mr.UpdatedAt.After(record.LastActivity) {
					record.LastActivity = mr.UpdatedAt.UTC()
				}
				persons[key] = record
			}
		}

		if projectMetrics.LastActivity.IsZero() {
			projectMetrics.LastActivity = until
		}
		projects[projectID] = projectMetrics
	}

	personSlice := make([]models.PersonMetrics, 0, len(persons))
	for _, person := range persons {
		personSlice = append(personSlice, person)
	}
	sort.SliceStable(personSlice, func(i, j int) bool {
		if personSlice[i].TotalCommits == personSlice[j].TotalCommits {
			return personSlice[i].PersonKey < personSlice[j].PersonKey
		}
		return personSlice[i].TotalCommits > personSlice[j].TotalCommits
	})

	projectSlice := make([]models.ProjectMetrics, 0, len(projects))
	for _, project := range projects {
		if project.LastActivity.IsZero() {
			project.LastActivity = until
		}
		projectSlice = append(projectSlice, project)
	}
	sort.SliceStable(projectSlice, func(i, j int) bool {
		return projectSlice[i].TotalCommits > projectSlice[j].TotalCommits
	})

	activitySlice := make([]models.ActivityPoint, 0, len(activities))
	for _, activity := range activities {
		if activity.Date.IsZero() {
			continue
		}
		activitySlice = append(activitySlice, activity)
	}
	sort.Slice(activitySlice, func(i, j int) bool {
		return activitySlice[i].Date.Before(activitySlice[j].Date)
	})

	commitEntries := make([]models.PersonDailyCommit, 0)
	for projectID, persons := range dailyCommits {
		for personKey, perDay := range persons {
			for day, count := range perDay {
				date, _ := time.Parse("2006-01-02", day)
				commitEntries = append(commitEntries, models.PersonDailyCommit{
					PersonKey: personKey,
					ProjectID: projectID,
					Date:      date,
					Commits:   count,
				})
			}
		}
	}

	var summary models.Summary
	for _, activity := range activitySlice {
		summary.TotalCommits += activity.Commits
		summary.TotalMergeRequests += activity.MergeRequests
	}
	summary.ActivePeople = len(personSlice)
	summary.ActiveProjects = len(projectSlice)

	return store.SyncSnapshot{
		People:       personSlice,
		Projects:     projectSlice,
		Activities:   activitySlice,
		Summary:      summary,
		DailyCommits: commitEntries,
	}, nil
}

func truncateDay(t time.Time) time.Time {
	year, month, day := t.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func isNotFound(err error) bool {
	var gitErr *gitlab.ErrorResponse
	if errors.As(err, &gitErr) {
		if gitErr.Response != nil && gitErr.Response.StatusCode == http.StatusNotFound {
			return true
		}
	}
	return false
}
