# task.md — GitLab Team Insights (Go + TS + Mantine) + Docker Compose + CI/CD

## 0) Цель
Сгенерировать репозиторий веб-приложения, которое:
- локально запускается одной командой через `docker compose`
- в будущем деплоится на облачный сервер (Docker Compose на VPS)
- хранит исходники на GitHub
- имеет CI для тестов/линта/сборки
- имеет release-пайплайн для публикации контейнеров в registry (GHCR)
- имеет deploy-пайплайн для выкатки новой версии на сервер

Приложение получает данные из **GitLab API** и показывает их в **удобном графическом и табличном виде** для анализа эффективности команды:
- кто и как часто делает изменения
- в каких репозиториях/проектах работает
- активность по Merge Requests, commits, reviews, comments, pipelines и т.д.
- метрики по людям и проектам + фильтры по периодам

> Важно: делаем авторизацию с GitLab Personal Access Token (PAT).

---

## 1) Техстек и общая архитектура

### Backend
- Go 1.22+ (или 1.23 если доступно)
- HTTP API: `chi` (или `gin`, но предпочтительнее `chi`), middleware, structured logging
- GitLab API client: официальный/популярный пакет (`xanzy/go-gitlab`)
- Хранилище: PostgreSQL (для кэша + исторических слепков метрик)
- Миграции: `goose` (или `migrate`)
- Конфигурация: env vars + `.env` (в докере), `viper` не обязателен
- Документация API: OpenAPI (минимально, можно static yaml)

### Frontend
- React + TypeScript
- Vite
- UI: Mantine (core + hooks + charts, если удобно)
- Графики: `recharts` (или `@mantine/charts`, если совместимо) — выбрать один
- Таблицы: Mantine Table / DataTable (через mantine components)
- Роутинг: `react-router`
- Запросы к API: `fetch` + тонкий слой (или `axios`)
- Состояние: минимально (React Query допускается, но не обязательно)

### Инфраструктура / запуск
- `docker compose` поднимает: `db`, `backend`, `frontend` (+ `caddy` для prod)
- Для dev:
  - фронт на Vite dev server (hot reload)
  - бэк на Go (пересборка через air/reflex) или просто docker build/run (достаточно)
- Для prod:
  - фронт собирается в static
  - отдаётся через Caddy
  - бэк отдельным контейнером
  - всё управляется docker compose на VPS

---

## 2) Основные сценарии (что должно уметь приложение)

### 2.1 Подключение к GitLab
- Админ вводит:
  - GitLab base URL (берется из настроек https://gitlab.atomdata-int.ru/)
  - PAT токен (в настройках приложения; хранить зашифрованно или хотя бы в БД как secret; для MVP допустимо хранить в env и не сохранять в БД)
  - название (или код) корневой группы, что бы в анализ входили репозитории которые входят в эту и дочерниу группы 
- Проверка токена (кнопка “Test connection”)

### 2.2 Сбор данных из GitLab
Собираем данные по выбранным группам/проектам за период (например 7/30/90 дней или custom):
- Users/Members (участники групп и проектов)
- Commits (по автору/проекту/времени)
- Merge Requests:
  - создано, смёрджено, закрыто
  - время до merge (cycle time)
  - количество комментариев/обсуждений
- Code reviews:
  - кто делал approvals/reviews (насколько позволяет API)
- Issues (опционально для MVP, можно позже)
- Pipelines (опционально): кто триггерит/чьи ветки/успешность (если доступно)
- Notes/Comments (опционально, но полезно)

Ограничения:
- Учитывать rate limits GitLab
- Кэшировать ответы в БД, чтобы UI не тормозил
- Делать инкрементальные обновления (сохранять “последний успешный sync”)

### 2.3 Визуализация
UI должен иметь:
- Дашборд “Overview”
  - активность по дням (line chart)
  - топ участников по commits/MR/reviews
  - топ проектов по активности
- Раздел “People”
  - таблица сотрудников с метриками
  - карточка сотрудника (drill-down): график активности + список MR/commits
- Раздел “Projects”
  - таблица проектов
  - карточка проекта: активность, участники, MR/commits
- Фильтры:
  - период (7/30/90/custom)
  - проекты/группы
  - пользователь
  - тип активности (commits/MR/reviews/comments)
- Экспорт:
  - CSV экспорт таблиц (MVP)
- Примечание по “эффективности”:
  - не делать “оценку человека”, а показывать измеримые метрики и тренды

---

## 3) Метрики (минимальный набор MVP)

Для каждого пользователя за период:
- `commits_count`
- `mrs_created`
- `mrs_merged`
- `mrs_closed`
- `mr_cycle_time_p50` и/или `avg_cycle_time` (время от created до merged)
- `reviews_count` (если можем достать approvals/review events)
- `comments_count` (если можем достать notes)
- `active_projects_count` (проекты, где была активность)

Для каждого проекта за период:
- commits_count
- mrs_created / merged
- unique_authors_count
- activity_by_day (time series)

Если какие-то метрики невозможно достать стабильно через API — логично деградируем (показываем то, что есть), без падения приложения.

---

## 4) Модель данных (PostgreSQL)

Нужны таблицы (минимально):
- `settings` (опционально) — base_url, выбранные группы/проекты
- `sync_runs` — история синков (started_at, finished_at, status, error)
- `gitlab_users` — user_id, username, name, avatar_url
- `projects` — project_id, path_with_namespace, name, web_url
- `events_commits` — id, project_id, author_id, committed_at, sha, message (коротко)
- `events_merge_requests` — mr_id, project_id, author_id, created_at, merged_at, state, title
- `daily_user_metrics` — user_id, date, commits, mrs_created, mrs_merged, comments, reviews
- `daily_project_metrics` — project_id, date, commits, mrs_created, mrs_merged, authors

Храним “сырые события” частично (коммиты/MR) + агрегаты по дням для быстрого UI.

---

## 5) Backend API (HTTP)

Префикс: `/api/v1`

### Health
- `GET /healthz` -> ok

### Settings
- `GET /settings`
- `PUT /settings` (base_url, projects/groups, period defaults)
- `POST /settings/test-connection` (проверка токена и base_url)

### Sync
- `POST /sync` (запустить синк вручную, принимает период и scope)
- `GET /sync/runs` (последние запуски)

### Data for UI
- `GET /overview?from=YYYY-MM-DD&to=YYYY-MM-DD&projects=...`
- `GET /people?from=&to=&projects=...`
- `GET /people/{userId}?from=&to=&projects=...`
- `GET /projects?from=&to=`
- `GET /projects/{projectId}?from=&to=`
- `GET /export/people.csv?...`
- `GET /export/projects.csv?...`

Требования:
- Ответы в JSON, единый формат ошибок (code/message/details)
- CORS (для dev)
- Логи request_id

---

## 6) Безопасность / доступ
MVP режим:
- один локальный “admin mode”, доступ без логина (или простой пароль через env)
- токен GitLab хранится:
  - в dev: `.env`
  - в prod: переменные окружения на сервере (в `.env` рядом с compose)
Позже можно добавить полноценную аутентификацию (OIDC).

---

## 7) Репозиторий: структура файлов (сгенерировать всё)
.
├─ README.md
├─ task.md
├─ docker-compose.yml
├─ .env.example
├─ .gitignore
├─ Makefile
├─ backend/
│  ├─ cmd/server/main.go
│  ├─ internal/
│  │  ├─ config/
│  │  ├─ http/
│  │  ├─ gitlab/
│  │  ├─ store/
│  │  ├─ metrics/
│  │  └─ sync/
│  ├─ migrations/
│  ├─ Dockerfile
│  ├─ go.mod
│  └─ go.sum
├─ frontend/
│  ├─ index.html
│  ├─ src/
│  │  ├─ app/
│  │  ├─ pages/
│  │  ├─ components/
│  │  ├─ api/
│  │  └─ main.tsx
│  ├─ vite.config.ts
│  ├─ tsconfig.json
│  ├─ package.json
│  ├─ Dockerfile
│  └─ …
└─ deploy/
├─ docker-compose.prod.yml
├─ Caddyfile (или nginx.conf)
└─ README.md


---

## 8) Docker / Compose (обязательно)

### docker-compose.yml (dev)
Сервисы:
- `db` (postgres:16)
- `backend` (build ./backend, expose 8080)
- `frontend` (build ./frontend, expose 5173) — dev server
Сеть общая.
`backend` подключается к `db` по service name.
Env:
- `POSTGRES_DSN`
- `GITLAB_BASE_URL`
- `GITLAB_TOKEN`
- `APP_ADMIN_PASSWORD` (опционально)
- `CORS_ORIGINS=http://localhost:5173`

### docker-compose.prod.yml (prod)
Сервисы:
- `db`
- `backend` (image: ghcr.io/<owner>/<repo>-backend:<tag>)
- `web` (image: ghcr.io/<owner>/<repo>-web:<tag>) — статический фронт + reverse proxy на backend
Порты: `80/443` наружу через `web`.
Секреты через `.env` на сервере.

---

## 9) CI/CD в GitHub Actions (сгенерировать)

### 9.1 CI (PR + push main)
Workflow: `.github/workflows/ci.yml`
- backend:
  - `go test ./...`
  - `golangci-lint` (если добавляем) либо минимум `go vet`
- frontend:
  - `npm ci`
  - `npm run lint` (eslint)
  - `npm run build`
- (опционально) собрать docker images (без пуша) чтобы проверить Dockerfile

### 9.2 Release контейнеров (tags)
Workflow: `.github/workflows/release.yml`
Триггер: push tag `v*.*.*`
- Buildx multi-arch (amd64 достаточно, arm64 опционально)
- Login в GHCR
- Публикация:
  - `ghcr.io/<owner>/<repo>-backend:<tag>`
  - `ghcr.io/<owner>/<repo>-web:<tag>`
  - также `<tag>` + `latest` (если релиз не pre-release)

### 9.3 Deploy на VPS
Workflow: `.github/workflows/deploy.yml`
Триггер:
- `workflow_dispatch` (ручной деплой)
- (опционально) push to main -> deploy “staging”
Шаги:
- SSH на сервер (secrets: `VPS_HOST`, `VPS_USER`, `VPS_SSH_KEY`, `VPS_PATH`)
- В папке `VPS_PATH`:
  - `docker compose -f docker-compose.prod.yml pull`
  - `docker compose -f docker-compose.prod.yml up -d`
  - `docker image prune -f` (аккуратно, опционально)
- Версию задаём через env `APP_VERSION` или напрямую в compose (лучше через `.env` на сервере)

---

## 10) UX/UI требования (Mantine)
- Тема Mantine (light/dark toggle)
- Layout: sidebar + header + content
- Страницы:
  - Overview
  - People
  - Person details
  - Projects
  - Project details
  - Settings (GitLab base url, token, scope, кнопка sync)
- Компоненты:
  - DateRangePicker
  - MultiSelect (projects/users)
  - KPI cards
  - Charts (line/bar)
  - DataTable с сортировкой/поиском

---

## 11) Требования к качеству
- Код читаемый, минимум магии
- Явные интерфейсы для GitLab client и Store, чтобы мокать в тестах
- Обработка ошибок без паники
- Логи в JSON (или хотя бы структурированные)
- Нормальные HTTP таймауты
- Не хранить гигантские payload в памяти без нужды

---

## 12) README (обязательно)
В `README.md` описать:
- что это за проект
- как запустить локально:
  1) `cp .env.example .env` и заполнить токен
  2) `docker compose up --build`
  3) открыть `http://localhost:5173`
- как запустить prod (через deploy/docker-compose.prod.yml)
- какие переменные окружения нужны
- ограничения по GitLab API

---

## 13) Acceptance Criteria (критерии готовности MVP)
1) `docker compose up --build` запускает db+backend+frontend без ручных правок
2) В Settings можно указать base_url + token + проекты (минимально список project IDs руками или через поиск)
3) Нажатие “Sync” тянет данные за выбранный период и сохраняет агрегаты в БД
4) Overview показывает график активности по дням и таблицу топ пользователей
5) People показывает таблицу по пользователям с фильтрами
6) Projects показывает таблицу проектов
7) Есть экспорт CSV людей/проектов
8) В GitHub Actions есть CI и release (tag -> пуш образов в GHCR)
9) Есть deploy workflow по SSH (manual dispatch) с pull+up

---

## 14) Ограничения MVP (явно зафиксировать)
- Без полноценной авторизации (только simple admin password или вообще без)
- Без сложной нормализации “кто чей commit” (используем данные GitLab как есть)
- Метрики reviews/comments — “best effort” (если API не отдаёт, показываем меньше)
- Self-hosted GitLab поддерживается через base_url

---

## 15) Что нужно сгенерировать (команда для Codex)
Сгенерируй **все файлы и папки** проекта согласно структуре, включая:
- рабочие Dockerfile для backend и frontend
- docker-compose (dev + prod)
- backend сервер с описанными эндпоинтами
- интеграцию с GitLab API (PAT, base_url)
- миграции postgres
- минимальный UI на Mantine со страницами и графиками/таблицами
- GitHub Actions workflows (ci/release/deploy)
- README + .env.example + Makefile

Сделай так, чтобы проект компилировался и запускался “из коробки”.