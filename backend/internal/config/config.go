package config

import (
	"fmt"
	"os"
	"strconv"
)

// Config contains runtime configuration for the backend service.
type Config struct {
	HTTPAddr                 string
	DatabaseURL              string
	DefaultGitLabBaseURL     string
	AllowedOrigins           []string
	GitLabRequestTimeout     int
	JiraBaseURL              string
	JiraProjectKeys          []string
	JiraUserEmail            string
	JiraAPIToken             string
	JiraRequestTimeout       int
	ConfluenceBaseURL        string
	ConfluenceSpaceKeys      []string
	ConfluenceUserEmail      string
	ConfluenceAPIToken       string
	ConfluenceRequestTimeout int
	// SyncTimeout bounds a full background sync run (seconds). It must be large
	// enough to cover a complete GitLab+Jira+Confluence pull, which can take
	// minutes; the sync is detached from the HTTP request so this is the only
	// overall limit that applies.
	SyncTimeout int
}

// Load reads configuration from environment variables and applies defaults.
func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:                 getEnv("HTTP_ADDR", ":8080"),
		DatabaseURL:              getEnv("DATABASE_URL", "postgres://postgres:postgres@db:5432/gitlab_insights?sslmode=disable"),
		DefaultGitLabBaseURL:     getEnv("GITLAB_BASE_URL", "https://gitlab.com"),
		AllowedOrigins:           splitAndTrim(os.Getenv("ALLOWED_ORIGINS")),
		GitLabRequestTimeout:     getEnvInt("GITLAB_REQUEST_TIMEOUT", 60),
		JiraBaseURL:              getEnv("JIRA_BASE_URL", ""),
		JiraProjectKeys:          splitAndTrim(os.Getenv("JIRA_PROJECT_KEYS")),
		JiraUserEmail:            getEnv("JIRA_EMAIL", ""),
		JiraAPIToken:             getEnv("JIRA_API_TOKEN", ""),
		JiraRequestTimeout:       getEnvInt("JIRA_REQUEST_TIMEOUT", 60),
		ConfluenceBaseURL:        getEnv("CONFLUENCE_BASE_URL", ""),
		ConfluenceSpaceKeys:      splitAndTrim(os.Getenv("CONFLUENCE_SPACE_KEYS")),
		ConfluenceUserEmail:      getEnv("CONFLUENCE_EMAIL", ""),
		ConfluenceAPIToken:       getEnv("CONFLUENCE_API_TOKEN", ""),
		ConfluenceRequestTimeout: getEnvInt("CONFLUENCE_REQUEST_TIMEOUT", 60),
		SyncTimeout:              getEnvInt("SYNC_TIMEOUT", 1800),
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}

	if len(cfg.AllowedOrigins) == 0 {
		cfg.AllowedOrigins = []string{"*"}
	}

	return cfg, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			return parsed
		}
	}
	return fallback
}

func splitAndTrim(value string) []string {
	if value == "" {
		return nil
	}
	result := []string{}
	current := ""
	for _, r := range value {
		if r == ',' {
			if trimmed := trim(current); trimmed != "" {
				result = append(result, trimmed)
			}
			current = ""
			continue
		}
		current += string(r)
	}
	if trimmed := trim(current); trimmed != "" {
		result = append(result, trimmed)
	}
	return result
}

func trim(v string) string {
	start := 0
	end := len(v)
	for start < end && (v[start] == ' ' || v[start] == '\t') {
		start++
	}
	for end > start && (v[end-1] == ' ' || v[end-1] == '\t') {
		end--
	}
	return v[start:end]
}
