package httpapi

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/regorov/gitlab-team-insights/backend/internal/config"
	gitlabclient "github.com/regorov/gitlab-team-insights/backend/internal/gitlab"
	"github.com/regorov/gitlab-team-insights/backend/internal/models"
	"github.com/regorov/gitlab-team-insights/backend/internal/service"
	"github.com/regorov/gitlab-team-insights/backend/internal/store"
)

// Handler wires HTTP routes with business logic.
type Handler struct {
	cfg         config.Config
	store       store.Store
	syncService *service.SyncService
	logger      *slog.Logger
}

// NewRouter builds chi router with all API routes configured.
func NewRouter(cfg config.Config, st store.Store, syncService *service.SyncService, logger *slog.Logger) http.Handler {
	handler := &Handler{
		cfg:         cfg,
		store:       st,
		syncService: syncService,
		logger:      logger,
	}

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(handler.corsMiddleware())

	r.Route("/api", func(api chi.Router) {
		api.Get("/health", handler.handleHealth)
		api.Route("/settings", func(settings chi.Router) {
			settings.Get("/", handler.getSettings)
			settings.Post("/", handler.updateSettings)
			settings.Post("/test", handler.testConnection)
		})
		api.Route("/teams", func(teams chi.Router) {
			teams.Get("/", handler.listTeams)
			teams.Post("/", handler.createTeam)
			teams.Put("/{id}", handler.updateTeam)
			teams.Delete("/{id}", handler.deleteTeam)
		})
		api.Post("/people/{personKey}/team", handler.assignPersonTeam)
		api.Post("/people/{personKey}/hidden", handler.setPersonHidden)
		api.Post("/sync", handler.runSync)
		api.Post("/sync/confluence", handler.runSyncConfluence)
		api.Post("/sync/gitlab", handler.runSyncGitLab)
		api.Post("/sync/jira", handler.runSyncJira)
		api.Get("/overview", handler.getOverview)
		api.Get("/people", handler.listPeople)
		api.Get("/people/{personKey}/project-activity", handler.personProjectActivity)
		api.Get("/projects", handler.listProjects)
		api.Get("/jira/activity", handler.getJiraActivity)
		api.Get("/reports/commits", handler.commitReport)
		api.Get("/reports/jira", handler.jiraReport)
		api.Get("/reports/confluence", handler.confluenceReport)
		api.Get("/export/people", handler.exportPeople)
		api.Get("/export/projects", handler.exportProjects)
	})

	r.Handle("/api/docs/openapi.yaml", http.FileServer(http.Dir("./api")))

	return r
}

func (h *Handler) handleHealth(w http.ResponseWriter, r *http.Request) {
	lastSync, _ := h.store.GetLastSyncTime(r.Context())
	resp := map[string]any{
		"status":    "ok",
		"timestamp": time.Now().UTC(),
		"lastSync":  lastSync,
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) getSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := h.store.GetSettings(r.Context())
	if err != nil {
		httpError(w, err)
		return
	}
	lastSync, _ := h.store.GetLastSyncTime(r.Context())
	projectIDs := settings.ProjectIDs
	if projectIDs == nil {
		projectIDs = []int{}
	}
	jiraProjects := settings.JiraProjectKeys
	if jiraProjects == nil {
		jiraProjects = []string{}
	}
	confluenceSpaces := settings.ConfluenceSpaceKeys
	if confluenceSpaces == nil {
		confluenceSpaces = []string{}
	}
	resp := map[string]any{
		"baseUrl":             settings.BaseURL,
		"projectIds":          projectIDs,
		"groupId":             settings.GroupID,
		"lookbackDays":        settings.LookbackDays,
		"hasToken":            settings.Token != "",
		"jiraBaseUrl":         settings.JiraBaseURL,
		"jiraProjectKeys":     jiraProjects,
		"jiraEmail":           settings.JiraEmail,
		"jiraHasToken":        settings.JiraToken != "",
		"confluenceBaseUrl":   settings.ConfluenceBaseURL,
		"confluenceSpaceKeys": confluenceSpaces,
		"confluenceEmail":     settings.ConfluenceEmail,
		"confluenceHasToken":  settings.ConfluenceToken != "",
		"lastSync":            lastSync,
	}
	writeJSON(w, http.StatusOK, resp)
}

type settingsRequest struct {
	BaseURL             string   `json:"baseUrl"`
	Token               string   `json:"token"`
	GroupID             int      `json:"groupId"`
	ProjectIDs          []int    `json:"projectIds"`
	LookbackDays        int      `json:"lookbackDays"`
	JiraBaseURL         string   `json:"jiraBaseUrl"`
	JiraEmail           string   `json:"jiraEmail"`
	JiraToken           string   `json:"jiraToken"`
	JiraProjectKeys     []string `json:"jiraProjectKeys"`
	ConfluenceBaseURL   string   `json:"confluenceBaseUrl"`
	ConfluenceEmail     string   `json:"confluenceEmail"`
	ConfluenceToken     string   `json:"confluenceToken"`
	ConfluenceSpaceKeys []string `json:"confluenceSpaceKeys"`
}

func (h *Handler) updateSettings(w http.ResponseWriter, r *http.Request) {
	var payload settingsRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		httpError(w, errBadRequest("invalid payload"))
		return
	}
	current, err := h.store.GetSettings(r.Context())
	if err != nil {
		httpError(w, err)
		return
	}
	settings := current
	if payload.BaseURL != "" {
		settings.BaseURL = payload.BaseURL
	}
	if payload.Token != "" {
		settings.Token = payload.Token
	}
	if payload.LookbackDays > 0 {
		settings.LookbackDays = payload.LookbackDays
	}
	if payload.ProjectIDs != nil {
		settings.ProjectIDs = payload.ProjectIDs
	}
	if payload.GroupID >= 0 {
		settings.GroupID = payload.GroupID
	}
	if payload.JiraBaseURL != "" {
		settings.JiraBaseURL = payload.JiraBaseURL
	}
	if payload.JiraEmail != "" {
		settings.JiraEmail = payload.JiraEmail
	}
	if payload.JiraToken != "" {
		settings.JiraToken = payload.JiraToken
	}
	if payload.JiraProjectKeys != nil {
		settings.JiraProjectKeys = payload.JiraProjectKeys
	}
	if payload.ConfluenceBaseURL != "" {
		settings.ConfluenceBaseURL = payload.ConfluenceBaseURL
	}
	if payload.ConfluenceEmail != "" {
		settings.ConfluenceEmail = payload.ConfluenceEmail
	}
	if payload.ConfluenceToken != "" {
		settings.ConfluenceToken = payload.ConfluenceToken
	}
	if payload.ConfluenceSpaceKeys != nil {
		settings.ConfluenceSpaceKeys = payload.ConfluenceSpaceKeys
	}
	if err := h.store.UpsertSettings(r.Context(), settings); err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "saved"})
}

func (h *Handler) testConnection(w http.ResponseWriter, r *http.Request) {
	var payload settingsRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		httpError(w, errBadRequest("invalid payload"))
		return
	}
	if payload.Token == "" {
		httpError(w, errBadRequest("token is required"))
		return
	}
	baseURL := payload.BaseURL
	if baseURL == "" {
		baseURL = h.cfg.DefaultGitLabBaseURL
	}
	client, err := gitlabclient.New(payload.Token, baseURL, h.cfg.GitLabRequestTimeout)
	if err != nil {
		httpError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if _, err := client.CurrentUser(ctx); err != nil {
		httpErrorStatus(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) runSync(w http.ResponseWriter, r *http.Request) {
	if err := h.syncService.Run(r.Context()); err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "sync-started"})
}

func (h *Handler) runSyncGitLab(w http.ResponseWriter, r *http.Request) {
	if err := h.syncService.RunGitLab(r.Context()); err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "gitlab-sync-started"})
}

func (h *Handler) runSyncJira(w http.ResponseWriter, r *http.Request) {
	if err := h.syncService.RunJira(r.Context()); err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "jira-sync-started"})
}

func (h *Handler) getOverview(w http.ResponseWriter, r *http.Request) {
	days := 30
	if v := r.URL.Query().Get("days"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil {
			days = parsed
		}
	}
	overview, err := h.store.GetOverview(r.Context(), days)
	if err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, overview)
}

func (h *Handler) listPeople(w http.ResponseWriter, r *http.Request) {
	people, err := h.store.ListPeople(r.Context())
	if err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, people)
}

func (h *Handler) listProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := h.store.ListProjects(r.Context())
	if err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, projects)
}

func (h *Handler) getJiraActivity(w http.ResponseWriter, r *http.Request) {
	personKey := r.URL.Query().Get("personKey")
	if personKey == "" {
		httpError(w, errBadRequest("person key is required"))
		return
	}
	since, err := parseDate(r.URL.Query().Get("since"))
	if err != nil {
		httpError(w, errBadRequest("invalid since date"))
		return
	}
	until, err := parseDate(r.URL.Query().Get("until"))
	if err != nil {
		httpError(w, errBadRequest("invalid until date"))
		return
	}
	if since.IsZero() {
		since = time.Now().AddDate(0, 0, -30)
	}
	if until.IsZero() {
		until = time.Now()
	}
	if since.After(until) {
		httpError(w, errBadRequest("since must be before until"))
		return
	}
	events, err := h.store.ListJiraActivity(r.Context(), personKey, since, until)
	if err != nil {
		httpError(w, err)
		return
	}

	byDate := map[string]int{}
	byType := map[string]int{}
	byProject := map[string]int{}
	for _, event := range events {
		key := truncateDay(event.OccurredAt).Format("2006-01-02")
		byDate[key]++
		byType[event.ActivityType]++
		byProject[event.ProjectKey]++
	}

	var days []models.JiraActivityDay
	for dateStr, count := range byDate {
		t, _ := time.Parse("2006-01-02", dateStr)
		days = append(days, models.JiraActivityDay{
			Date:  t,
			Count: count,
		})
	}
	sort.Slice(days, func(i, j int) bool {
		return days[i].Date.Before(days[j].Date)
	})

	response := models.JiraActivityResponse{
		Events: events,
		Summary: models.JiraActivitySummary{
			ByDate:    days,
			ByType:    byType,
			ByProject: byProject,
			Total:     len(events),
		},
	}
	writeJSON(w, http.StatusOK, response)
}

func (h *Handler) personProjectActivity(w http.ResponseWriter, r *http.Request) {
	personKey := chi.URLParam(r, "personKey")
	if personKey == "" {
		httpError(w, errBadRequest("person key is required"))
		return
	}
	if decoded, err := url.PathUnescape(personKey); err == nil {
		personKey = decoded
	}
	year, _ := strconv.Atoi(r.URL.Query().Get("year"))
	month, _ := strconv.Atoi(r.URL.Query().Get("month"))
	report, err := h.store.GetPersonProjectCalendar(r.Context(), personKey, year, month)
	if err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (h *Handler) commitReport(w http.ResponseWriter, r *http.Request) {
	year, _ := strconv.Atoi(r.URL.Query().Get("year"))
	month, _ := strconv.Atoi(r.URL.Query().Get("month"))
	var projectID *int
	if v := r.URL.Query().Get("projectId"); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil && parsed > 0 {
			projectID = new(int)
			*projectID = parsed
		}
	}
	report, err := h.store.GetCommitCalendar(r.Context(), year, month, projectID)
	if err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (h *Handler) jiraReport(w http.ResponseWriter, r *http.Request) {
	year, _ := strconv.Atoi(r.URL.Query().Get("year"))
	month, _ := strconv.Atoi(r.URL.Query().Get("month"))
	report, err := h.store.GetJiraMatrix(r.Context(), year, month)
	if err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (h *Handler) confluenceReport(w http.ResponseWriter, r *http.Request) {
	year, _ := strconv.Atoi(r.URL.Query().Get("year"))
	month, _ := strconv.Atoi(r.URL.Query().Get("month"))
	report, err := h.store.GetConfluenceMatrix(r.Context(), year, month)
	if err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (h *Handler) listTeams(w http.ResponseWriter, r *http.Request) {
	teams, err := h.store.ListTeams(r.Context())
	if err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, teams)
}

type teamRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (h *Handler) createTeam(w http.ResponseWriter, r *http.Request) {
	var payload teamRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		httpError(w, errBadRequest("invalid payload"))
		return
	}
	if payload.Name == "" {
		httpError(w, errBadRequest("name is required"))
		return
	}
	team, err := h.store.CreateTeam(r.Context(), models.Team{Name: payload.Name, Description: payload.Description})
	if err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, team)
}

func (h *Handler) updateTeam(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		httpError(w, errBadRequest("invalid team id"))
		return
	}
	var payload teamRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		httpError(w, errBadRequest("invalid payload"))
		return
	}
	if payload.Name == "" {
		httpError(w, errBadRequest("name is required"))
		return
	}
	team, err := h.store.UpdateTeam(r.Context(), models.Team{ID: id, Name: payload.Name, Description: payload.Description})
	if err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, team)
}

func (h *Handler) deleteTeam(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		httpError(w, errBadRequest("invalid team id"))
		return
	}
	if err := h.store.DeleteTeam(r.Context(), id); err != nil {
		httpError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type assignTeamRequest struct {
	TeamID *int `json:"teamId"`
}

type visibilityRequest struct {
	Hidden bool `json:"hidden"`
}

func (h *Handler) assignPersonTeam(w http.ResponseWriter, r *http.Request) {
	personKey := chi.URLParam(r, "personKey")
	if personKey == "" {
		httpError(w, errBadRequest("person key is required"))
		return
	}
	if decoded, err := url.PathUnescape(personKey); err == nil {
		personKey = decoded
	}
	var payload assignTeamRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		httpError(w, errBadRequest("invalid payload"))
		return
	}
	if err := h.store.AssignTeam(r.Context(), personKey, payload.TeamID); err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (h *Handler) setPersonHidden(w http.ResponseWriter, r *http.Request) {
	personKey := chi.URLParam(r, "personKey")
	if personKey == "" {
		httpError(w, errBadRequest("person key is required"))
		return
	}
	if decoded, err := url.PathUnescape(personKey); err == nil {
		personKey = decoded
	}
	var payload visibilityRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		httpError(w, errBadRequest("invalid payload"))
		return
	}
	if err := h.store.SetPersonHidden(r.Context(), personKey, payload.Hidden); err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (h *Handler) exportPeople(w http.ResponseWriter, r *http.Request) {
	people, err := h.store.ListPeople(r.Context())
	if err != nil {
		httpError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", "attachment; filename=people.csv")
	writer := csv.NewWriter(w)
	defer writer.Flush()
	writer.Write([]string{"name", "username", "email", "total_commits", "open_mrs", "merged_mrs", "comments", "last_activity", "hidden"})
	for _, person := range people {
		writer.Write([]string{
			person.Name,
			person.Username,
			person.Email,
			strconv.Itoa(person.TotalCommits),
			strconv.Itoa(person.OpenedMergeRequests),
			strconv.Itoa(person.MergedMergeRequests),
			strconv.Itoa(person.Comments),
			person.LastActivity.Format(time.RFC3339),
			strconv.FormatBool(person.Hidden),
		})
	}
}

func (h *Handler) exportProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := h.store.ListProjects(r.Context())
	if err != nil {
		httpError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", "attachment; filename=projects.csv")
	writer := csv.NewWriter(w)
	defer writer.Flush()
	writer.Write([]string{"project", "total_commits", "open_mrs", "merged_mrs", "last_activity"})
	for _, project := range projects {
		writer.Write([]string{
			project.Name,
			strconv.Itoa(project.TotalCommits),
			strconv.Itoa(project.OpenedMergeRequests),
			strconv.Itoa(project.MergedMergeRequests),
			project.LastActivity.Format(time.RFC3339),
		})
	}
}

func (h *Handler) corsMiddleware() func(next http.Handler) http.Handler {
	allowed := h.cfg.AllowedOrigins
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")
			if origin == "" {
				next.ServeHTTP(w, r)
				return
			}
			if containsOrigin(allowed, origin) || containsOrigin(allowed, "*") {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
				w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,DELETE,OPTIONS")
			}
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func containsOrigin(list []string, target string) bool {
	for _, origin := range list {
		if origin == target || origin == "*" {
			return true
		}
	}
	return false
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

type clientError struct {
	message string
}

func (e clientError) Error() string {
	return e.message
}

func errBadRequest(message string) error {
	return clientError{message: message}
}

func httpError(w http.ResponseWriter, err error) {
	if err == nil {
		return
	}
	switch err.(type) {
	case clientError:
		httpErrorStatus(w, http.StatusBadRequest, err)
	default:
		httpErrorStatus(w, http.StatusInternalServerError, err)
	}
}

func httpErrorStatus(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func parseDate(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, nil
	}
	layouts := []string{
		"2006-01-02",
		time.RFC3339,
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, value); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("unable to parse date %q", value)
}

func truncateDay(t time.Time) time.Time {
	year, month, day := t.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func (h *Handler) runSyncConfluence(w http.ResponseWriter, r *http.Request) {
	if err := h.syncService.RunConfluence(r.Context()); err != nil {
		httpError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "confluence-sync-started"})
}
