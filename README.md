# GitLab Team Insights

GitLab Team Insights — это full-stack приложение, которое подключается к GitLab с помощью Personal Access Token и визуализирует активность команды: коммиты, merge request'ы, активных людей и проекты. Стек: Go + PostgreSQL на backend, React + TypeScript + Mantine на frontend. В репозитории уже настроены Docker Compose окружения и GitHub Actions для CI/CD.

## Возможности
- сохранение настроек GitLab (base URL, PAT, список проектов, lookback period)
- ручной запуск синхронизации с GitLab API (коммиты и merge requests)
- кэширование агрегированных метрик в PostgreSQL
- дашборд Overview (KPI карточки + график активности)
- таблицы людей и проектов + экспорт CSV
- управление справочником команд (Teams) + назначение команды каждому пользователю
- страница Reports с матрицей «участник × дни месяца» (выбор года/месяца в тулбаре)
- страница настроек с тестом подключения и запуском синка
- OpenAPI спецификация `backend/api/openapi.yaml`
- docker-compose окружения для dev и prod (с Caddy в продакшене)
- GitHub Actions: CI (тесты + сборка), release (публикация образов в GHCR), deploy (SSH на VPS)

## Структура репозитория
```
backend/   Go API, миграции goose и Dockerfile
web/       Vite + Mantine frontend
deploy/    Caddyfile для прод окружения
.github/   workflows CI/CD
```

## Локальный запуск
1. Скопируйте `.env.example` -> `.env` и при необходимости обновите значения.
2. Соберите и поднимите сервисы: `docker compose up --build`
3. Frontend dev server доступен на `http://localhost:5173`, API — `http://localhost:8080`.
4. Откройте страницу Settings и укажите:
   - GitLab base URL (для self-hosted инстанса)
   - PAT токен с правами `api`
   - либо список Project IDs (через запятую), либо Group ID (тогда проекты подтянутся автоматически)
   - Lookback days (7/30/90)
5. Нажмите **Test connection**, затем **Save** и **Sync now**.

## Продакшен запуск
1. На сервере подготовьте `.env` с параметрами подключения к PostgreSQL и GitLab.
2. Скопируйте репозиторий (или соберите артефакты) в `${VPS_PATH}`.
3. Выполните `docker compose -f docker-compose.prod.yml --env-file .env up -d --build`.
4. Caddy слушает `:80`, проксирует `/api` на backend и статику на frontend.

### Необходимые переменные окружения
- `DATABASE_URL` — строка подключения к Postgres (используется backend'ом).
- `HTTP_ADDR` — адрес HTTP-сервера backend (по умолчанию `:8080`).
- `GITLAB_BASE_URL` — базовый URL GitLab инстанса.
- `ALLOWED_ORIGINS` — список origin'ов через запятую для CORS.
- `VITE_API_BASE_URL` — endpoint API для frontend (dev).
- Для продакшена нужно создать файл `.env` рядом с `docker-compose.prod.yml` и передать туда `DATABASE_URL`, `GITLAB_BASE_URL`, `ALLOWED_ORIGINS` и т.д.

## GitHub Actions
- `.github/workflows/ci.yml` — тесты Go + lint/build фронта + проверка docker build.
- `.github/workflows/release.yml` — buildx и публикация образов в GHCR по тегу `v*.*.*`.
- `.github/workflows/deploy.yml` — деплой на VPS (нужны секреты `VPS_HOST`, `VPS_USER`, `VPS_SSH_KEY`, `VPS_PATH`).

## Полезные команды
```bash
make dev          # docker compose up --build
make prod         # docker compose.prod up (нужен .env)
make backend-test # go test ./...
make frontend-build
make lint         # go vet + npm run lint
```

## Ограничения MVP
- Нет полноценной multi-user авторизации — только конфигурация администратора.
- Метрики reviews/comments собираются best-effort из GitLab API (данные зависят от прав токена).
- Issues/pipelines не реализованы, но архитектура позволяет добавить их позже.
