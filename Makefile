SHELL := /bin/bash

.PHONY: dev prod test lint backend-test frontend-build

dev:
	docker compose up --build

prod:
	docker compose -f docker-compose.prod.yml --env-file .env up -d --build

backend-test:
	cd backend && go test ./...

frontend-build:
	cd web && npm run build

test: backend-test frontend-build

lint:
	cd backend && go vet ./...
	cd web && npm run lint
