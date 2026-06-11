package jira

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/regorov/gitlab-team-insights/backend/internal/models"
)

// Client wraps Jira REST API calls with minimal functionality.
type Client struct {
	baseURL    string
	httpClient *http.Client
	authHeader string
	logger     *slog.Logger
}

// FetchResult bundles issue snapshots and activity events from a sync call.
type FetchResult struct {
	Issues []models.JiraIssue
	Events []models.JiraActivityEvent
}

// New creates a Jira API client.
//
// authType selects the authentication scheme:
//   - "cloud": Basic auth with user (email) + API token — Jira Cloud.
//   - "pat":   Bearer auth with token — Jira Data Center/Server personal access token.
//   - "basic": Basic auth with user (username) + token (password) — Jira DC/Server.
//   - "" (legacy): infer from user — empty user → Bearer (PAT), otherwise Basic.
func New(baseURL, authType, user, token string, timeoutSeconds int) (*Client, error) {
	if baseURL == "" {
		return nil, fmt.Errorf("jira base URL is required")
	}
	if !strings.HasPrefix(baseURL, "http") {
		baseURL = "https://" + baseURL
	}
	baseURL = strings.TrimSuffix(baseURL, "/")
	if token == "" {
		return nil, fmt.Errorf("jira credentials are required")
	}
	user = strings.TrimSpace(user)
	authType = strings.ToLower(strings.TrimSpace(authType))

	basicHeader := func() string {
		auth := base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%s", user, token)))
		return "Basic " + auth
	}

	var authHeader string
	switch authType {
	case "pat", "bearer":
		authHeader = "Bearer " + token
	case "cloud", "basic":
		if user == "" {
			return nil, fmt.Errorf("jira %s auth requires a user (email/username)", authType)
		}
		authHeader = basicHeader()
	case "", "auto":
		if user == "" {
			authHeader = "Bearer " + token
		} else {
			authHeader = basicHeader()
		}
	default:
		return nil, fmt.Errorf("unknown jira auth type %q (expected cloud, pat or basic)", authType)
	}
	client := &Client{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: time.Duration(timeoutSeconds) * time.Second,
		},
		authHeader: authHeader,
		logger:     slog.Default(),
	}
	return client, nil
}

// CurrentUser calls /rest/api/2/myself to verify credentials and returns the
// authenticated user's display name. Used by the "Test Jira connection" endpoint
// to surface auth errors (401/403) immediately instead of mid-sync.
func (c *Client) CurrentUser(ctx context.Context) (string, error) {
	reqURL := fmt.Sprintf("%s/rest/api/2/myself", c.baseURL)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", c.authHeader)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("jira auth check failed (status=%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var me struct {
		DisplayName  string `json:"displayName"`
		Name         string `json:"name"`
		EmailAddress string `json:"emailAddress"`
	}
	if err := json.Unmarshal(body, &me); err != nil {
		return "", err
	}
	switch {
	case me.DisplayName != "":
		return me.DisplayName, nil
	case me.Name != "":
		return me.Name, nil
	default:
		return me.EmailAddress, nil
	}
}

// FetchActivity pulls issue updates for the specified projects since the given date.
// It returns both issue snapshots (one per unique issue) and the normalized
// activity events extracted from each issue's history.
func (c *Client) FetchActivity(ctx context.Context, projectKeys []string, since time.Time) (FetchResult, error) {
	var result FetchResult
	if len(projectKeys) == 0 {
		return result, fmt.Errorf("at least one jira project key is required")
	}
	for _, projectKey := range projectKeys {
		if err := c.fetchProjectActivity(ctx, projectKey, since, &result); err != nil {
			return result, err
		}
	}
	return result, nil
}

func (c *Client) fetchProjectActivity(ctx context.Context, projectKey string, since time.Time, result *FetchResult) error {
	startAt := 0
	// Explicit ORDER BY makes pagination deterministic on hosted Jira; without
	// it, Jira's default ordering can shift between pages and silently drop
	// rows at page boundaries when totals exceed maxResults.
	jql := fmt.Sprintf(`project = "%s" AND updated >= "%s" ORDER BY created ASC, key ASC`, projectKey, since.Format("2006-01-02"))
	pages := 0
	for {
		reqURL := fmt.Sprintf("%s/rest/api/latest/search", c.baseURL)
		values := url.Values{}
		values.Set("jql", jql)
		values.Set("expand", "changelog,renderedFields,names")
		// *all returns every issue field including instance-specific custom fields
		// (sprint, story points, etc.) — needed for AI-grade exports.
		values.Set("fields", "*all")
		values.Set("startAt", strconv.Itoa(startAt))
		values.Set("maxResults", "100")

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL+"?"+values.Encode(), nil)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", c.authHeader)
		req.Header.Set("Accept", "application/json")

		c.logger.Info("jira http request", "url", req.URL.String())

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return err
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return err
		}
		if resp.StatusCode >= 300 {
			return fmt.Errorf("jira search failed (project=%s startAt=%d url=%s status=%d): %s",
				projectKey, startAt, req.URL.String(), resp.StatusCode, string(body))
		}

		var search searchResponse
		if err := json.Unmarshal(body, &search); err != nil {
			return err
		}

		pages++
		c.logger.Info("jira page",
			"project", projectKey,
			"page", pages,
			"startAt", startAt,
			"returned", len(search.Issues),
			"total", search.Total,
		)

		fetchedAt := time.Now().UTC()
		for _, raw := range search.Issues {
			var issue jiraIssue
			if err := json.Unmarshal(raw, &issue); err != nil {
				return err
			}
			result.Issues = append(result.Issues, buildIssueSnapshot(issue, raw, fetchedAt))
			result.Events = append(result.Events, extractIssueEvents(issue)...)
		}

		// Trust the empty-page signal, not search.Total. Some hosted Jira
		// instances report a capped or stale Total, which would prematurely
		// end pagination if used as the loop guard.
		if len(search.Issues) == 0 {
			break
		}
		startAt += len(search.Issues)
		// Safety brake: extremely unlikely to need >5000 pages, but prevents
		// runaway loops on a misbehaving server.
		if pages > 5000 {
			c.logger.Warn("jira pagination safety brake hit", "project", projectKey, "pages", pages)
			break
		}
	}
	c.logger.Info("jira project fetch complete", "project", projectKey, "pages", pages, "issues_collected", len(result.Issues))
	return nil
}

// CountIssues runs a JQL with maxResults=0 to get just Jira's reported total —
// useful for diagnosing sync coverage without pulling all data.
func (c *Client) CountIssues(ctx context.Context, jql string) (int, error) {
	reqURL := fmt.Sprintf("%s/rest/api/latest/search", c.baseURL)
	values := url.Values{}
	values.Set("jql", jql)
	values.Set("fields", "summary")
	values.Set("maxResults", "0")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL+"?"+values.Encode(), nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", c.authHeader)
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, err
	}
	if resp.StatusCode >= 300 {
		return 0, fmt.Errorf("jira count failed (status=%d): %s", resp.StatusCode, string(body))
	}
	var search searchResponse
	if err := json.Unmarshal(body, &search); err != nil {
		return 0, err
	}
	return search.Total, nil
}

type searchResponse struct {
	StartAt int               `json:"startAt"`
	Total   int               `json:"total"`
	Issues  []json.RawMessage `json:"issues"`
}

type jiraIssue struct {
	Key       string             `json:"key"`
	Fields    jiraIssueFields    `json:"fields"`
	Changelog jiraIssueChangeLog `json:"changelog"`
}

type jiraIssueFields struct {
	Project     jiraProject      `json:"project"`
	Summary     string           `json:"summary"`
	Description json.RawMessage  `json:"description"`
	IssueType   *jiraNamedField  `json:"issuetype"`
	Status      *jiraStatusField `json:"status"`
	Priority    *jiraNamedField  `json:"priority"`
	Resolution  *jiraNamedField  `json:"resolution"`
	Labels      []string         `json:"labels"`
	Components  []jiraComponent  `json:"components"`
	FixVersions []jiraNamedField `json:"fixVersions"`
	Assignee    *jiraUser        `json:"assignee"`
	Reporter    *jiraUser        `json:"reporter"`
	Creator     jiraUser         `json:"creator"`
	Created     string           `json:"created"`
	Updated     string           `json:"updated"`
	DueDate     string           `json:"duedate"`
	Comment     jiraCommentBlock `json:"comment"`
	Worklog     jiraWorklogBlock `json:"worklog"`
	Parent      *jiraParent      `json:"parent"`
}

type jiraProject struct {
	Key string `json:"key"`
}

type jiraParent struct {
	Key string `json:"key"`
}

type jiraComponent struct {
	Name string `json:"name"`
}

type jiraNamedField struct {
	Name string `json:"name"`
}

type jiraStatusField struct {
	Name           string          `json:"name"`
	StatusCategory *jiraNamedField `json:"statusCategory"`
}

type jiraUser struct {
	AccountID    string `json:"accountId"`
	DisplayName  string `json:"displayName"`
	EmailAddress string `json:"emailAddress"`
}

type jiraCommentBlock struct {
	Comments []jiraComment `json:"comments"`
}

type jiraComment struct {
	ID      string   `json:"id"`
	Author  jiraUser `json:"author"`
	Body    string   `json:"body"`
	Created string   `json:"created"`
	Updated string   `json:"updated"`
}

type jiraWorklogBlock struct {
	Worklogs []jiraWorklog `json:"worklogs"`
}

type jiraWorklog struct {
	ID               string   `json:"id"`
	Author           jiraUser `json:"author"`
	Started          string   `json:"started"`
	TimeSpent        string   `json:"timeSpent"`
	TimeSpentSeconds int      `json:"timeSpentSeconds"`
}

type jiraIssueChangeLog struct {
	Histories []jiraHistory `json:"histories"`
}

type jiraHistory struct {
	Author  jiraUser          `json:"author"`
	Created string            `json:"created"`
	Items   []jiraHistoryItem `json:"items"`
}

type jiraHistoryItem struct {
	Field      string `json:"field"`
	FromString string `json:"fromString"`
	ToString   string `json:"toString"`
}

func buildIssueSnapshot(issue jiraIssue, raw json.RawMessage, fetchedAt time.Time) models.JiraIssue {
	snap := models.JiraIssue{
		Key:         issue.Key,
		ProjectKey:  issue.Fields.Project.Key,
		Summary:     issue.Fields.Summary,
		Description: extractDescription(issue.Fields.Description),
		Labels:      append([]string{}, issue.Fields.Labels...),
		Components:  make([]string, 0, len(issue.Fields.Components)),
		FixVersions: make([]string, 0, len(issue.Fields.FixVersions)),
		DueDate:     issue.Fields.DueDate,
		Raw:         append(json.RawMessage(nil), raw...),
		FetchedAt:   fetchedAt,
	}
	if issue.Fields.IssueType != nil {
		snap.IssueType = issue.Fields.IssueType.Name
	}
	if issue.Fields.Status != nil {
		snap.Status = issue.Fields.Status.Name
		if issue.Fields.Status.StatusCategory != nil {
			snap.StatusCategory = issue.Fields.Status.StatusCategory.Name
		}
	}
	if issue.Fields.Priority != nil {
		snap.Priority = issue.Fields.Priority.Name
	}
	if issue.Fields.Resolution != nil {
		snap.Resolution = issue.Fields.Resolution.Name
	}
	for _, c := range issue.Fields.Components {
		snap.Components = append(snap.Components, c.Name)
	}
	for _, v := range issue.Fields.FixVersions {
		snap.FixVersions = append(snap.FixVersions, v.Name)
	}
	if issue.Fields.Assignee != nil {
		snap.AssigneeKey = userKey(*issue.Fields.Assignee)
		snap.AssigneeName = issue.Fields.Assignee.DisplayName
	}
	if issue.Fields.Reporter != nil {
		snap.ReporterKey = userKey(*issue.Fields.Reporter)
		snap.ReporterName = issue.Fields.Reporter.DisplayName
	}
	if issue.Fields.Parent != nil {
		snap.ParentKey = issue.Fields.Parent.Key
	}
	if t, err := parseJiraTime(issue.Fields.Created); err == nil {
		snap.IssueCreatedAt = &t
	}
	if t, err := parseJiraTime(issue.Fields.Updated); err == nil {
		snap.IssueUpdatedAt = &t
	}
	return snap
}

// extractDescription handles both Server/DC (plain string) and Cloud (ADF JSON
// object) shapes. Server/DC instances send "description" as a string in wiki
// markup; Cloud sends an ADF object. We store either as a string so AI consumers
// have something to read.
func extractDescription(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	// Object/array (ADF on Cloud) — keep the raw JSON text.
	return string(raw)
}

func userKey(u jiraUser) string {
	if u.EmailAddress != "" {
		return u.EmailAddress
	}
	return u.AccountID
}

func extractIssueEvents(issue jiraIssue) []models.JiraActivityEvent {
	var events []models.JiraActivityEvent
	projectKey := issue.Fields.Project.Key
	component := ""
	if len(issue.Fields.Components) > 0 {
		component = issue.Fields.Components[0].Name
	}
	epicKey := ""
	if issue.Fields.Parent != nil {
		epicKey = issue.Fields.Parent.Key
	}

	base := func(user jiraUser, activityType, detail, timestamp string) (models.JiraActivityEvent, bool) {
		if timestamp == "" {
			return models.JiraActivityEvent{}, false
		}
		t, err := parseJiraTime(timestamp)
		if err != nil {
			return models.JiraActivityEvent{}, false
		}
		personKey := user.EmailAddress
		if personKey == "" {
			personKey = user.AccountID
		}
		if strings.TrimSpace(personKey) == "" {
			personKey = "unknown"
		}
		return models.JiraActivityEvent{
			IssueKey:     issue.Key,
			ProjectKey:   projectKey,
			EpicKey:      epicKey,
			Component:    component,
			PersonKey:    personKey,
			PersonName:   user.DisplayName,
			ActivityType: activityType,
			OccurredAt:   t,
			Details:      detail,
		}, true
	}

	if issue.Fields.Created != "" && (issue.Fields.Creator != jiraUser{}) {
		if ev, ok := base(issue.Fields.Creator, "issue-created", "", issue.Fields.Created); ok {
			events = append(events, ev)
		}
	}
	for _, comment := range issue.Fields.Comment.Comments {
		if ev, ok := base(comment.Author, "comment", "comment", comment.Updated); ok {
			events = append(events, ev)
		}
	}
	for _, worklog := range issue.Fields.Worklog.Worklogs {
		detail := fmt.Sprintf("worklog %s", worklog.TimeSpent)
		if ev, ok := base(worklog.Author, "worklog", detail, worklog.Started); ok {
			events = append(events, ev)
		}
	}
	for _, history := range issue.Changelog.Histories {
		for _, item := range history.Items {
			detail := fmt.Sprintf("change %s", item.Field)
			ev, ok := base(history.Author, "change:"+item.Field, detail, history.Created)
			if !ok {
				continue
			}
			ev.ChangeField = item.Field
			ev.ChangeFrom = sanitizeText(item.FromString)
			ev.ChangeTo = sanitizeText(item.ToString)
			events = append(events, ev)
		}
	}

	return events
}

func parseJiraTime(value string) (time.Time, error) {
	if strings.TrimSpace(value) == "" {
		return time.Time{}, fmt.Errorf("empty time")
	}
	layouts := []string{
		time.RFC3339,
		"2006-01-02T15:04:05.000-0700",
		"2006-01-02T15:04:05-0700",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, value); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("unknown jira time format: %s", value)
}

func sanitizeText(value string) string {
	if utf8.ValidString(value) {
		return value
	}
	var builder strings.Builder
	for len(value) > 0 {
		r, size := utf8.DecodeRuneInString(value)
		if r == utf8.RuneError && size == 1 {
			value = value[size:]
			continue
		}
		builder.WriteRune(r)
		value = value[size:]
	}
	return builder.String()
}
