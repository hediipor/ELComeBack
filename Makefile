-include .env
export

GOOSE := github.com/pressly/goose/v3/cmd/goose@v3.24.3

.PHONY: db-up migrate seed run test

db-up:
	docker compose up -d --wait db

migrate:
	go run $(GOOSE) -dir db/migrations postgres "$(DATABASE_URL)" up

# Demo shop, local dev only
seed: migrate
	go run $(GOOSE) -dir db/seed -no-versioning postgres "$(DATABASE_URL)" up

run:
	cd backend && go run .

# Needs Postgres up (make db-up)
test: migrate
	cd backend && go test -count=1 ./...
	cd barber-app && npm test
