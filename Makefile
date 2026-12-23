DATABASE_URL ?= postgres://an_user:an_password@localhost:5432/an_opendata?sslmode=disable

.PHONY: up down migrate-up migrate-down sqlc test build api ingest

up:
	docker compose -f deploy/docker-compose.yml up -d postgres

down:
	docker compose -f deploy/docker-compose.yml down

migrate-up:
	goose -dir internal/db/migrations postgres "$(DATABASE_URL)" up

migrate-down:
	goose -dir internal/db/migrations postgres "$(DATABASE_URL)" down

sqlc:
	sqlc generate

test:
	go test -v ./...

build:
	go build -o bin/api ./cmd/api
	go build -o bin/ingest ./cmd/ingest

api:
	DATABASE_URL="$(DATABASE_URL)" go run ./cmd/api

ingest:
	DATABASE_URL="$(DATABASE_URL)" go run ./cmd/ingest sync --legislature=17 --only=amo,dossiers,scrutins
