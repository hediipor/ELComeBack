-include .env
export

GOOSE := github.com/pressly/goose/v3/cmd/goose@v3.24.3

.PHONY: db-up migrate run test

db-up:
	docker compose up -d --wait db

migrate:
	go run $(GOOSE) -dir db/migrations postgres "$(DATABASE_URL)" up

run:
	cd backend && go run .

test:
	cd backend && go test ./...
