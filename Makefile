-include .env
export

GOOSE := github.com/pressly/goose/v3/cmd/goose@v3.24.3

.PHONY: db-up migrate seed run test add-shop reset-password

db-up:
	docker compose up -d --wait db

migrate:
	go run $(GOOSE) -dir db/migrations postgres "$(DATABASE_URL)" up

# Demo shop, local dev only
seed: migrate
	go run $(GOOSE) -dir db/seed -no-versioning postgres "$(DATABASE_URL)" up

run:
	cd backend && go run .

# make add-shop ARGS='-slug salon-ali -name "صالون علي" -email ali@example.com -at "36.80, 10.18"'
# Prints the shop's password once.
add-shop reset-password:
	cd backend && go run . $@ $(ARGS)

# Needs Postgres up (make db-up)
test: migrate
	cd backend && go test -count=1 ./...
	cd barber-app && npm test
