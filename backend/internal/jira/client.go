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

// New creates a Jira API client.
// For Jira Cloud: provide email + API token (uses Basic auth).
// For Jira Data Center / Server with a Personal Access Token: leave email empty and provide the PAT as token (uses Bearer auth).
func New(baseURL, email, token string, timeoutSeconds int) (*Client, error) {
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
	email = strings.TrimSpace(email)
	var authHeader string
	if email == "" {
		// Jira Data Center / Server: Personal Access Token via Bearer auth.
		authHeader = "Bearer " + token
	} else {
		// Jira Cloud: Basic auth with email:token.
		auth := base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%s", email, token)))
		authHeader = "Basic " + auth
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

// FetchActivity pulls issue updates for the specified projects since the given date.
func (c *Client) FetchActivity(ctx context.Context, projectKeys []string, since time.Time) ([]models.JiraActivityEvent, error) {
	if len(projectKeys) == 0 {
		return nil, fmt.Errorf("at least one jira project key is required")
	}
	var events []models.JiraActivityEvent
	for _, projectKey := range projectKeys {
		projectEvents, err := c.fetchProjectActivity(ctx, projectKey, since)
		if err != nil {
			return nil, err
		}
		events = append(events, projectEvents...)
	}
	return events, nil
}

func (c *Client) fetchProjectActivity(ctx context.Context, projectKey string, since time.Time) ([]models.JiraActivityEvent, error) {
	var (
		startAt int
		events  []models.JiraActivityEvent
	)
	jql := fmt.Sprintf(`project = "%s" AND updated >= "%s"`, projectKey, since.Format("2006-01-02"))
	for {
		reqURL := fmt.Sprintf("%s/rest/api/latest/search", c.baseURL)
		values := url.Values{}
		values.Set("jql", jql)
		values.Set("expand", "changelog")
		values.Set("fields", "project,summary,created,creator,comment,worklog,components,parent")
		values.Set("startAt", strconv.Itoa(startAt))
		values.Set("maxResults", "100")

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL+"?"+values.Encode(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", c.authHeader)
		req.Header.Set("Accept", "application/json")

		c.logger.Info("jira http request", "url", req.URL.String(), "headers", req.Header)

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		if resp.StatusCode >= 300 {
			return nil, fmt.Errorf("jira search failed (project=%s startAt=%d url=%s status=%d): %s",
				projectKey, startAt, req.URL.String(), resp.StatusCode, string(body))
		}

		var search searchResponse
		if err := json.Unmarshal(body, &search); err != nil {
			return nil, err
		}

		for _, issue := range search.Issues {
			events = append(events, extractIssueEvents(issue)...)
		}

		startAt += len(search.Issues)
		if startAt >= search.Total || len(search.Issues) == 0 {
			break
		}
	}
	return events, nil
}

type searchResponse struct {
	StartAt int         `json:"startAt"`
	Total   int         `json:"total"`
	Issues  []jiraIssue `json:"issues"`
}

type jiraIssue struct {
	Key       string             `json:"key"`
	Fields    jiraIssueFields    `json:"fields"`
	Changelog jiraIssueChangeLog `json:"changelog"`
}

type jiraIssueFields struct {
	Project    jiraProject      `json:"project"`
	Created    string           `json:"created"`
	Creator    jiraUser         `json:"creator"`
	Comment    jiraCommentBlock `json:"comment"`
	Worklog    jiraWorklogBlock `json:"worklog"`
	Components []jiraComponent  `json:"components"`
	Parent     *jiraParent      `json:"parent"`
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

	appendEvent := func(user jiraUser, activityType, detail string, timestamp string) {
		if timestamp == "" {
			return
		}
		t, err := parseJiraTime(timestamp)
		if err != nil {
			return
		}
		personKey := user.EmailAddress
		if personKey == "" {
			personKey = user.AccountID
		}
		if strings.TrimSpace(personKey) == "" {
			personKey = "unknown"
		}
		events = append(events, models.JiraActivityEvent{
			IssueKey:     issue.Key,
			ProjectKey:   projectKey,
			EpicKey:      epicKey,
			Component:    component,
			PersonKey:    personKey,
			PersonName:   user.DisplayName,
			ActivityType: activityType,
			OccurredAt:   t,
			Details:      detail,
		})
	}

	if issue.Fields.Created != "" && (issue.Fields.Creator != jiraUser{}) {
		appendEvent(issue.Fields.Creator, "issue-created", "", issue.Fields.Created)
	}

	for _, comment := range issue.Fields.Comment.Comments {
		appendEvent(comment.Author, "comment", "comment", comment.Updated)
	}

	for _, worklog := range issue.Fields.Worklog.Worklogs {
		detail := fmt.Sprintf("worklog %s", worklog.TimeSpent)
		appendEvent(worklog.Author, "worklog", detail, worklog.Started)
	}

	for _, history := range issue.Changelog.Histories {
		for _, item := range history.Items {
			detail := fmt.Sprintf("change %s", item.Field)
			appendEvent(history.Author, "change:"+item.Field, detail, history.Created)
		}
	}

	return events
}

func parseJiraTime(value string) (time.Time, error) {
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
