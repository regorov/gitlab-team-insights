# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What This Project Is

**GitLab Team Insights** is a full-stack dashboard that aggregates and visualizes team activity from GitLab, Jira, and Confluence. It has no user authentication — it's a single-admin tool.

**Stack:** Go 1.22 backend (chi router, pgx, goose migrations) + React 18 / TypeScript / Mantine UI frontend, PostgreSQL 15, Docker Compose deployment.

## Commands

### Development (Docker)
```bash
make dev           # Start full stack with hot-reload (air for backend, Vite for frontend)
make prod          # Start production stack (requires .env)
```

### Backend (Go)
```bash
cd backend
go test ./...                         # Run all backend tests
go test ./internal/service/...        # Run tests for a specific package
go vet ./...                          # Lint
```

### Frontend (React)
```bash
cd web
npm run dev        # Vite dev server on :5173
npm run build      # TypeScript check + bundle
npm run lint       # ESLint
```

### Combined
```bash
make test          # backend go test + frontend build
make lint          # go vet + npm run lint
```

## Environment Setup

Copy `.env.example` → `.env`. Key variables:

| Variable | Purpose | Default |
|---|---|---|
| `DATABASE_URL` | PostgreSQL connection string | `postgres://postgres:postgres@db:5432/gitlab_insights?sslmode=disable` |
| `HTTP_ADDR` | Backend listen address | `:8080` |
| `GITLAB_BASE_URL` | GitLab instance URL | `https://gitlab.com` |
| `ALLOWED_ORIGINS` | CORS origins | `*` |
| `VITE_API_BASE_URL` | API base for frontend | `http://localhost:8080/api` |

Jira and Confluence credentials are optional (stored in the `settings` DB table, configurable via the Settings UI).

## Architecture

### Backend (`backend/`)

Entry point: `backend/cmd/api/main.go` — loads env, connects to DB, runs goose migrations, starts HTTP server.

| Package | Role |
|---|---|
| `internal/config` | Loads all config from environment variables |
| `internal/models` | Shared data structs (PersonMetrics, ProjectMetrics, JiraActivityEvent, etc.) |
| `internal/httpapi/router.go` | All HTTP handlers in one file (chi router) |
| `internal/service/sync.go` | Orchestrates sync from GitLab/Jira/Confluence APIs |
| `internal/store/store.go` | Storage interface |
| `internal/store/postgres.go` | PostgreSQL implementation |
| `internal/gitlab`, `internal/jira`, `internal/confluence` | API clients for each integration |
| `internal/database` | DB connection (pgx) + goose migration runner |

**Data flow:** `SyncService` calls each API client → normalizes into models → calls `Store.ReplaceMetrics()` (atomic snapshot update). Settings are a singleton row in the `settings` table (id=1), configurable at runtime via `POST /api/settings`.

### Frontend (`web/src/`)

| Path | Role |
|---|---|
| `App.tsx` | React Router route definitions |
| `layout/AppLayout.tsx` | Mantine AppShell with sidebar nav |
| `api/client.ts` | Typed fetch wrapper; base URL from `VITE_API_BASE_URL` |
| `types/index.ts` | TypeScript interfaces matching backend models |
| `pages/` | One component per route |
| `components/` | Shared display components (KpiCard, ActivityChart, matrix cards, etc.) |

### Database Migrations (`backend/migrations/`)

Migrations use **goose** embedded into the binary at build time. Files are numbered sequentially (`0001_init.sql` → `0011_settings_confluence.sql`). Adding a new migration: create `NNNN_description.sql` following the existing pattern — goose runs them automatically on startup.

Core tables: `settings` (singleton config), `people_metrics`, `project_metrics`, `daily_activity`, `person_daily_commits`, `teams`, `person_teams`, `jira_activity`, `confluence_activity`, `sync_runs`.

### API Routes (prefix `/api`)

- `GET/POST /settings` — runtime configuration
- `POST /sync`, `/sync/gitlab`, `/sync/jira`, `/sync/confluence` — trigger data sync
- `GET /overview`, `/people`, `/projects` — main data queries
- `GET /reports/commits`, `/reports/jira`, `/reports/confluence` — report data with `?year=&month=` params
- `GET /export/people`, `/export/export/projects` — CSV export
- `GET/POST/PUT/DELETE /teams` — team management
- `POST /people/{personKey}/team`, `/people/{personKey}/hidden` — person actions

### Production Deployment

`docker-compose.prod.yml` + `deploy/Caddyfile`: Caddy proxies `/api/*` → backend (`:8080`), everything else → nginx serving the built frontend. Multi-arch images (amd64/arm64) published to GHCR on `v*.*.*` tags via GitHub Actions.
