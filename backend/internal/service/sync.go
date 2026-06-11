package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"sync"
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

	mu      sync.Mutex // guards running
	running bool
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

// RunInBackground starts a sync detached from the caller's request context.
//
// Sync runs (a full GitLab group + paginated Jira/Confluence pull) routinely
// take minutes. When they ran inline on the HTTP request, a browser/proxy
// timeout cancelled r.Context() mid-run, which aborted the API calls before the
// final Replace* write — so nothing was persisted and the UI showed empty data
// with no clear error. Running detached with a generous own timeout fixes that.
//
// Only one sync runs at a time; if one is already in progress this returns
// false and does nothing.
func (s *SyncService) RunInBackground(name string, fn func(context.Context) error) bool {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		s.logger.Warn("sync already in progress; ignoring trigger", "sync", name)
		return false
	}
	s.running = true
	s.mu.Unlock()

	go func() {
		timeout := time.Duration(s.cfg.SyncTimeout) * time.Second
		if timeout <= 0 {
			timeout = 30 * time.Minute
		}
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		defer func() {
			s.mu.Lock()
			s.running = false
			s.mu.Unlock()
		}()

		start := time.Now()
		s.logger.Info("background sync started", "sync", name, "timeout", timeout)
		if err := fn(ctx); err != nil {
			s.logger.Error("background sync failed", "sync", name, "err", err, "elapsed", time.Since(start))
			// Record the failure centrally so every error path (including ones
			// before data collection, e.g. an expired token) shows up in the
			// sync status history. Use a detached context: ctx may already be
			// cancelled/timed-out, which would also fail this write.
			if rerr := s.store.RecordSync(context.Background(), name+"-error", err.Error()); rerr != nil {
				s.logger.Warn("record sync error failed", "sync", name, "err", rerr)
			}
			return
		}
		s.logger.Info("background sync finished", "sync", name, "elapsed", time.Since(start))
	}()
	return true
}

// IsRunning reports whether a background sync is currently in progress.
func (s *SyncService) IsRunning() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

// Run executes synchronization immediately.
func (s *SyncService) Run(ctx context.Context) error {
	if err := s.RunGitLab(ctx); err != nil {
		return err
	}
	if err := s.RunJira(ctx, time.Time{}); err != nil {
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
	mrSince := syncStartDate(until)

	commitSince, err := s.store.GetLastGitLabCommitDate(ctx)
	if err != nil {
		return err
	}
	if commitSince.IsZero() {
		commitSince = mrSince
	}

	s.logger.Info("gitlab sync started", "projects", len(projectIDs), "commit_since", commitSince, "mr_since", mrSince, "until", until)

	snapshot, err := s.collect(ctx, client, projectIDs, commitSince, mrSince, until)
	if err != nil {
		return err
	}

	if err := s.store.ReplaceMetrics(ctx, snapshot); err != nil {
		return err
	}

	if err := s.store.RecordSync(ctx, "gitlab-success", fmt.Sprintf("synced %d projects", len(projectIDs))); err != nil {
		s.logger.Warn("record sync failed", "err", err)
	}

	s.logger.Info("gitlab sync finished")
	return nil
}

// RunJira triggers Jira synchronization only.
// If since is non-zero it overrides the incremental watermark (use to force a wider re-sync).
func (s *SyncService) RunJira(ctx context.Context, since time.Time) error {
	s.logger.Info("RunJira called", "override_since", since)
	settings, err := s.store.GetSettings(ctx)
	if err != nil {
		s.logger.Error("RunJira: failed to get settings", "err", err)
		return err
	}
	s.logger.Info("RunJira: settings loaded", "jira_base_url", settings.JiraBaseURL, "jira_email", settings.JiraEmail, "has_token", settings.JiraToken != "", "project_keys", settings.JiraProjectKeys)
	return s.syncJira(ctx, settings, since)
}

func (s *SyncService) syncJira(ctx context.Context, settings models.Settings, override time.Time) error {
	if settings.JiraBaseURL == "" || len(settings.JiraProjectKeys) == 0 || settings.JiraToken == "" {
		s.logger.Info("jira sync skipped; configuration incomplete", "base_url", settings.JiraBaseURL, "project_keys", settings.JiraProjectKeys, "has_token", settings.JiraToken != "")
		return nil
	}
	client, err := jiraclient.New(settings.JiraBaseURL, settings.JiraAuthType, settings.JiraEmail, settings.JiraToken, s.cfg.JiraRequestTimeout)
	if err != nil {
		return err
	}

	var start time.Time
	if !override.IsZero() {
		start = override
	} else {
		start, err = s.lastJiraSince(ctx)
		if err != nil {
			return err
		}
	}
	s.logger.Info("jira sync started", "base_url", settings.JiraBaseURL, "projects", settings.JiraProjectKeys, "since", start)
	result, err := client.FetchActivity(ctx, settings.JiraProjectKeys, start)
	if err != nil {
		return err
	}
	s.logger.Info("jira fetch complete", "issues", len(result.Issues), "events", len(result.Events))
	if err := s.store.ReplaceJiraIssues(ctx, result.Issues); err != nil {
		return err
	}
	if err := s.store.ReplaceJiraActivity(ctx, result.Events); err != nil {
		return err
	}
	if err := s.store.RecordSync(ctx, "jira-success", fmt.Sprintf("jira issues %d events %d", len(result.Issues), len(result.Events))); err != nil {
		s.logger.Warn("record jira sync failed", "err", err)
	}
	s.logger.Info("jira sync finished", "issues", len(result.Issues), "events", len(result.Events))
	return nil
}

func (s *SyncService) RunConfluence(ctx context.Context) error {
	settings, err := s.store.GetSettings(ctx)
	if err != nil {
		return err
	}
	return s.syncConfluence(ctx, settings)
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

// resyncOverlap: incremental watermark guard against future-dated records.
// resyncOverlap re-scans a small window before the stored watermark on every
// incremental run, so edits to issues/pages that were already at the high-water
// mark aren't missed (re-fetched rows are deduped on insert).
const resyncOverlap = 48 * time.Hour

// watermarkSince converts a stored "last activity" timestamp into the start time
// for the next incremental pull: clamped to now (a future watermark would freeze
// syncing), shifted back by the overlap, and floored at the default start date.
func watermarkSince(last, now time.Time) time.Time {
	start := syncStartDate(now)
	if last.IsZero() {
		return start
	}
	if last.After(now) {
		last = now
	}
	last = last.Add(-resyncOverlap)
	if last.Before(start) {
		return start
	}
	return last
}

// lastJiraSince returns the incremental start time for Jira sync:
// the occurred_at of the latest stored event, or the default start date on first run.
func (s *SyncService) lastJiraSince(ctx context.Context) (time.Time, error) {
	last, err := s.store.GetLastJiraEventTime(ctx)
	if err != nil {
		return time.Time{}, err
	}
	return watermarkSince(last, time.Now().UTC()), nil
}

// lastConfluenceSince returns the incremental start time for Confluence sync:
// the occurred_at of the latest stored event, or the default start date on first run.
func (s *SyncService) lastConfluenceSince(ctx context.Context) (time.Time, error) {
	last, err := s.store.GetLastConfluenceEventTime(ctx)
	if err != nil {
		return time.Time{}, err
	}
	return watermarkSince(last, time.Now().UTC()), nil
}

func syncStartDate(now time.Time) time.Time {
	start := time.Date(2025, time.October, 1, 0, 0, 0, 0, time.UTC)
	if start.After(now) {
		return now
	}
	return start
}

type dayStats struct {
	commits      int
	linesAdded   int
	linesRemoved int
}


func (s *SyncService) collect(ctx context.Context, client *gitlabclient.Client, projectIDs []int, commitSince, mrSince, until time.Time) (store.SyncSnapshot, error) {
	persons := map[string]models.PersonMetrics{}
	projects := map[int]models.ProjectMetrics{}
	activities := map[string]models.ActivityPoint{}
	dailyCommits := map[int]map[string]map[string]*dayStats{}
	var commitDetails []models.Commit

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

		commits, err := client.ListCommits(ctx, projectID, commitSince, until)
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
				projectDaily = map[string]map[string]*dayStats{}
				dailyCommits[projectID] = projectDaily
			}
			personDaily := projectDaily[key]
			if personDaily == nil {
				personDaily = map[string]*dayStats{}
				projectDaily[key] = personDaily
			}
			ds := personDaily[dateKey]
			if ds == nil {
				ds = &dayStats{}
				personDaily[dateKey] = ds
			}
			ds.commits++
			if commit.Stats != nil {
				ds.linesAdded += commit.Stats.Additions
				ds.linesRemoved += commit.Stats.Deletions
			}

			title := commit.Title
			if title == "" {
				title = commit.Message
			}
			webURL := commit.WebURL
			if webURL == "" {
				webURL = commit.ID
			}
			commitDetails = append(commitDetails, models.Commit{
				SHA:         commit.ID,
				ProjectID:   projectID,
				PersonKey:   key,
				CommittedAt: commitTime,
				Title:       title,
				WebURL:      webURL,
			})
		}

		mrs, err := client.ListMergeRequests(ctx, projectID, mrSince, until)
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
			for day, ds := range perDay {
				date, _ := time.Parse("2006-01-02", day)
				commitEntries = append(commitEntries, models.PersonDailyCommit{
					PersonKey:    personKey,
					ProjectID:    projectID,
					Date:         date,
					Commits:      ds.commits,
					LinesAdded:   ds.linesAdded,
					LinesRemoved: ds.linesRemoved,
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
		Commits:      commitDetails,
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
