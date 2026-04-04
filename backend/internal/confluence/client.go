package confluence

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/regorov/gitlab-team-insights/backend/internal/models"
)

// Client fetches Confluence activity via REST API.
type Client struct {
	baseURL    string
	httpClient *http.Client
	authHeader string
}

// New creates a Confluence client.
// For Confluence Cloud: provide email + API token (uses Basic auth).
// For Confluence Data Center / Server with a Personal Access Token: leave email empty and provide the PAT as token (uses Bearer auth).
func New(baseURL, email, token string, timeoutSeconds int) (*Client, error) {
	if baseURL == "" {
		return nil, fmt.Errorf("confluence base URL is required")
	}
	if !strings.HasPrefix(baseURL, "http") {
		baseURL = "https://" + baseURL
	}
	baseURL = strings.TrimSuffix(baseURL, "/")
	if token == "" {
		return nil, fmt.Errorf("confluence credentials are required")
	}
	email = strings.TrimSpace(email)
	var authHeader string
	if email == "" {
		authHeader = "Bearer " + token
	} else {
		auth := base64.StdEncoding.EncodeToString([]byte(fmt.Sprintf("%s:%s", email, token)))
		authHeader = "Basic " + auth
	}
	return &Client{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: time.Duration(timeoutSeconds) * time.Second,
		},
		authHeader: authHeader,
	}, nil
}

// FetchActivity downloads content history from the given spaces since date.
func (c *Client) FetchActivity(ctx context.Context, spaceKeys []string, since time.Time, logger *slog.Logger) ([]models.ConfluenceActivityEvent, error) {
	if len(spaceKeys) == 0 {
		return nil, fmt.Errorf("at least one confluence space key is required")
	}
	var events []models.ConfluenceActivityEvent
	for _, space := range spaceKeys {
		spaceEvents, err := c.fetchSpace(ctx, space, since, logger)
		if err != nil {
			return nil, err
		}
		events = append(events, spaceEvents...)
	}
	return events, nil
}

const pageLimit = 100

func (c *Client) fetchSpace(ctx context.Context, space string, since time.Time, logger *slog.Logger) ([]models.ConfluenceActivityEvent, error) {
	cql := fmt.Sprintf("space=\"%s\" AND lastmodified>=%s", space, since.Format("2006-01-02"))
	var (
		start  int
		events []models.ConfluenceActivityEvent
	)
	for {
		params := url.Values{}
		params.Set("cql", cql)
		params.Set("expand", "content.history,content.version,content.space")
		params.Set("limit", "100")
		params.Set("start", fmt.Sprintf("%d", start))
		reqURL := fmt.Sprintf("%s/rest/api/search?%s", c.baseURL, params.Encode())

		if logger != nil {
			logger.Info("confluence request", "space", space, "url", reqURL, "start", start)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", c.authHeader)
		req.Header.Set("Accept", "application/json")

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, err
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			return nil, err
		}
		if logger != nil {
			logger.Info("confluence response", "space", space, "status", resp.StatusCode, "bytes", len(body))
		}
		if resp.StatusCode >= 300 {
			return nil, fmt.Errorf("confluence search failed (space=%s url=%s status=%d): %s", space, reqURL, resp.StatusCode, string(body))
		}

		var payload searchResponse
		if err := json.Unmarshal(body, &payload); err != nil {
			return nil, err
		}
		if logger != nil {
			logger.Info("confluence result batch", "space", space, "count", len(payload.Results), "total", payload.TotalSize, "start", start)
		}
		for _, result := range payload.Results {
			events = append(events, extractEvents(result.Content)...)
		}
		start += len(payload.Results)
		if len(payload.Results) < pageLimit || start >= payload.TotalSize {
			break
		}
	}
	return events, nil
}

type searchResponse struct {
	Results   []searchResult `json:"results"`
	TotalSize int            `json:"totalSize"`
}

// searchResult is the top-level item returned by /rest/api/search.
// The actual content (with history/version/space) is nested under "content".
type searchResult struct {
	Content contentResult `json:"content"`
}

type contentResult struct {
	ID      string          `json:"id"`
	Type    string          `json:"type"`
	Title   string          `json:"title"`
	Space   spaceDescriptor `json:"space"`
	History historyBlock    `json:"history"`
	Version versionBlock    `json:"version"`
}

type spaceDescriptor struct {
	Key string `json:"key"`
}

type historyBlock struct {
	CreatedBy   userDescriptor `json:"createdBy"`
	CreatedDate string         `json:"createdDate"`
	LastUpdated updateBlock    `json:"lastUpdated"`
}

type versionBlock struct {
	Number  int            `json:"number"`
	By      userDescriptor `json:"by"`
	When    string         `json:"when"`
	Message string         `json:"message"`
}

type updateBlock struct {
	By   userDescriptor `json:"by"`
	When string         `json:"when"`
}

type userDescriptor struct {
	DisplayName  string `json:"displayName"`
	EmailAddress string `json:"email"`
	AccountID    string `json:"accountId"`
}

func extractEvents(content contentResult) []models.ConfluenceActivityEvent {
	var events []models.ConfluenceActivityEvent
	spaceKey := content.Space.Key
	if content.History.CreatedDate != "" && (content.History.CreatedBy != userDescriptor{}) {
		if t, err := parseTime(content.History.CreatedDate); err == nil {
			events = append(events, models.ConfluenceActivityEvent{
				ContentID:    content.ID,
				ContentType:  content.Type,
				SpaceKey:     spaceKey,
				PersonKey:    userKey(content.History.CreatedBy),
				PersonName:   sanitize(content.History.CreatedBy.DisplayName),
				ActivityType: "create",
				OccurredAt:   t,
				Details:      "create " + sanitize(content.Title),
			})
		}
	}
	if content.Version.When != "" && (content.Version.By != userDescriptor{}) {
		if t, err := parseTime(content.Version.When); err == nil {
			action := "update"
			if content.Version.Number == 1 {
				action = "create"
			}
			detail := action
			if msg := strings.TrimSpace(content.Version.Message); msg != "" {
				detail = fmt.Sprintf("%s %s", action, sanitize(msg))
			}
			events = append(events, models.ConfluenceActivityEvent{
				ContentID:    content.ID,
				ContentType:  content.Type,
				SpaceKey:     spaceKey,
				PersonKey:    userKey(content.Version.By),
				PersonName:   sanitize(content.Version.By.DisplayName),
				ActivityType: action,
				OccurredAt:   t,
				Details:      detail,
			})
		}
	}
	return events
}

func userKey(user userDescriptor) string {
	if user.EmailAddress != "" {
		return user.EmailAddress
	}
	if user.AccountID != "" {
		return user.AccountID
	}
	return "unknown"
}

func parseTime(value string) (time.Time, error) {
	layouts := []string{
		time.RFC3339,
		"2006-01-02T15:04:05.000Z",
		"2006-01-02T15:04:05Z0700",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, value); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("unknown confluence time format: %s", value)
}

func sanitize(value string) string {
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
