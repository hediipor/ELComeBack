# Raj3a (رجعة) — digital loyalty cards for Tunisian barbers

Read this file and `docs/PLAN.md` before every task. Planning happens in a separate session;
this repo is where the building happens. When you finish a task, tick it in `docs/PLAN.md`
and add one line to its "Log" section (date, what changed, anything left open).

## The product
- A client scans a QR code by the barber's mirror -> a small web page -> "Add to Google Wallet"
  (Apple Wallet later). No app to install.
- After joining, the client lands on a web card (`/c/{token}`) with the same QR. It is the card for iPhones and
  the way back for a lost card (the barber shows its QR from the client list).
- Each haircut the barber scans the client's card -> +1 stamp. 6 stamps -> the 7th haircut is free
  (configurable per shop).
- 30 days without a visit, if the client asked for reminders, at most twice -> the card gets a "توحشناك! وقتاش نرنجو راسك؟" message.
- The card carries the shop's location so the phone can show it when the client walks past.
- The barber sees a client list: name, visits, last visit.

## Architecture
```
Client phone (Wallet card) --join/open--> Go backend <--stamp/redeem-- Barber PWA
                                            |    \
                                     PostgreSQL   Google Wallet API (later Apple APNs)
                                            ^
                             daily scheduler -> /internal/reminders/run
```
- `backend/`  Go (std `net/http` + chi), `pgx` for Postgres, SQL migrations with goose,
  `html/template` for the client-facing join page. Single binary, runs on Cloud Run.
- `barber-app/`  PWA (Vite + TypeScript, no framework unless it pays for itself), camera QR scan.
- `db/migrations/`  SQL migrations.
- Local dev: `docker compose up` for Postgres only.
- Hosting target: one container on Cloud Run (the backend also serves the barber app), Neon Postgres.
  Free tiers. Steps in `docs/deploy.md`.

## Rules that don't bend
- Secrets (Google service-account key, Apple cert, HMAC key) live only in the backend, read from env.
  Never in the PWA, never committed. `.env.example` lists every variable.
- The server decides every stamp. A card QR carries a signed token (client id + HMAC), never a
  bare id. Reject unknown or forged tokens. One stamp per client per 6 hours (blocks double scans).
- Barber endpoints require auth (one login per shop for the MVP). Rate-limit login and join.
- Validate all input at the HTTP boundary. Phone numbers: Tunisian format (+216, 8 digits).
- Keep it small: no feature, option or abstraction the current task doesn't need.
- Every non-trivial piece of logic (stamp counting, redeem, token signing, reminder selection)
  gets a test.

## Language on anything a client or barber reads
Tunisian Derja in Arabic script, French loanwords as Tunisians say them. Never Egyptian or
formal MSA phrasing.
- client -> كليان (plural الكليانات), never حريف/زبون
- haircut -> حجامة (plural حجامات), never حلاقة/حلقات
- "comes" -> يجي (read "yji")
- free -> بلاش
- Reminder text: "توحشناك! وقتاش نرنجو راسك؟"
UI strings live in one file per app so they can be reviewed in one place.

## Commands
Fill these in as they come to exist (make targets preferred):
- `make add-shop`, `make reset-password` (operator commands, see the Makefile)
- `make db-up`, `make migrate`, `make seed` (demo shop, local only), `make run`, `make test`
- In `barber-app/`: `npm run dev`, `npm run phone`, `npm run test-card`
