# Raj3a (رجعة)

Digital loyalty cards for Tunisian barbers. See [CLAUDE.md](CLAUDE.md) and [docs/PLAN.md](docs/PLAN.md).

## Local setup

Needs Go 1.26+, Docker with Compose, and make.

```bash
cp .env.example .env   # then set HMAC_KEY (openssl rand -hex 32)
make db-up      # Postgres 16 in Docker
make seed       # migrations + demo shop (login in db/seed/)
make run        # backend on :8080
```

Join page of the demo shop: http://localhost:8080/j/salon-el-houma

```bash
make test       # needs Postgres up
```
