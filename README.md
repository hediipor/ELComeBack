# Raj3a (رجعة)

Digital loyalty cards for Tunisian barbers. See [CLAUDE.md](CLAUDE.md) and [docs/PLAN.md](docs/PLAN.md).

## Local setup

Needs Go 1.24+, Docker with Compose, and make.

```bash
cp .env.example .env
make db-up      # Postgres 16 in Docker
make migrate    # apply db/migrations
make run        # backend on :8080
```

```bash
curl localhost:8080/healthz
make test
```
