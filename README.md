# Raj3a (رجعة)

Digital loyalty cards for Tunisian barbers. See [CLAUDE.md](CLAUDE.md) and [docs/PLAN.md](docs/PLAN.md).

## Local setup

Needs Go 1.26+, Node 22.18+, Docker with Compose, and make.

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

To open another shop: `make add-shop` (see the Makefile). To put it online: [docs/deploy.md](docs/deploy.md).

Google Wallet is optional locally; to turn it on see [docs/google-wallet.md](docs/google-wallet.md).

## Barber app

With `make run` going in another terminal:

```bash
cd barber-app
npm install
npm run dev          # http://localhost:5173
npm run test-card    # prints a client card QR to scan
```

### On a phone

`npm run phone` serves it over HTTPS on your network. With the phone on the same Wi-Fi, open the
`Network:` address it prints and accept the certificate warning. The camera works; installing as an
app does not (self-signed certificate).

To test installing: plug the phone in with USB debugging on, run `npm run build` then `npm run preview`,
add port forwarding `4173 -> localhost:4173` in desktop Chrome at `chrome://inspect/#devices`, open
`http://localhost:4173` on the phone and choose "Install app".
