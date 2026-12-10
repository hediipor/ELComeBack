# Raj3a — build plan

Status legend: [ ] todo · [x] done. Claude Code ticks boxes and appends to the Log.

## Phase 0 — Scaffold
- [x] git repo, .gitignore, README, .env.example
- [x] Go module in backend/, chi router, /healthz
- [x] docker-compose with Postgres 16, Makefile (db-up, migrate, run, test)
- [x] goose migrations wired up

## Phase 1 — Core backend
- [x] Schema: shops, clients, visits (kind: stamp | redeem), reminders_sent
- [x] Shop login (email + password hash, session cookie)
- [x] Join flow: GET /j/{shopSlug} page (Derja) -> POST name + phone -> client created
- [x] Signed card token (HMAC) + verify
- [x] POST /api/stamp, POST /api/redeem (auth, 6h rule, reward threshold per shop)
- [x] GET /api/clients (name, stamps now, total visits, last visit)
- [x] Tests for stamping, redeem, token, 6h rule

## Phase 2 — Barber PWA
- [x] Login screen
- [x] Camera QR scanner -> shows client + stamps -> "زيد ختم" / "حجامة بلاش" buttons
- [x] Client list with search, sorted by last visit
- [ ] Installable (manifest + service worker), works on a mid-range Android phone

## Phase 3 — Google Wallet
- [ ] Issuer account + service account (manual steps documented in docs/google-wallet.md)
- [x] Loyalty class per shop, loyalty object per client
- [x] "Add to Google Wallet" button on the join page (signed JWT link)
- [x] Stamp/redeem updates the object (balance + message)
- [x] Shop location on the object for nearby display

## Phase 4 — Reminders
- [ ] /internal/reminders/run (secret header): clients with last visit > 30 days and no reminder in 30 days
- [ ] Sends the توحشناك message through Google Wallet, records it
- [ ] Test for the selection logic

## Phase 5 — Deploy
- [ ] Dockerfile (distroless), Cloud Run service, Neon database, secrets in Secret Manager
- [ ] Cloud Scheduler daily job for reminders
- [ ] Barber PWA on Cloudflare Pages
- [ ] Domain + HTTPS, first real shop pilot

## Phase 6 — Apple Wallet (needs the $99/yr developer account)
- [ ] Pass Type ID cert, .pkpass builder, PassKit web service, APNs updates

## Decisions
- Go over Symfony: single binary, cheap hosting, good for the CV.
- Google Wallet first: most Tunisian clients are on Android.
- Managed free tiers over a VPS until there are several paying shops.

## Log
- 2026-12-10: Phase 0 done (git, Go + chi /healthz, Postgres 16 compose, goose, Makefile); `make test` and `curl /healthz` pass. Open: 00001 migration is an empty placeholder.
- 2026-12-10: Phase 1 done (schema, login, join page, signed card tokens, stamp/redeem, client list, `make seed`); `make test` passes. Open: a client who loses their card cannot get it again (revisit in Phase 3); no logout; session cookie is SameSite=Strict, so the PWA and API must share a site (Phase 2/5); Derja strings in backend/strings.go need a native read.
- 2026-12-10: Phase 2 built (barber-app/, plus POST /api/card to view a card before stamping); full flow tested in a desktop browser with a simulated camera. Works on an iPhone over Wi-Fi. Open: not yet tried or installed on a real Android phone; Derja strings in barber-app/src/strings.ts need a native read.
- 2026-12-10: Phase 3 code done and tested against a fake Wallet API; manual steps in docs/google-wallet.md. Open: issuer + service account not created yet, so nothing has run against real Google; join button is plain text, swap in the official artwork before requesting publishing access; shop location is set by SQL.
