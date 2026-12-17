# AlphaForge API

Go HTTP API for the AlphaForge research workspace.

## Run

```sh
cd backend
cp .env.example .env
# Set OPENROUTER_API_KEY and optionally NEWS_RSS_URLS in .env
go test ./...
go run ./cmd/server
```

## Implemented routes

- `GET /health` — process health and database connectivity state.
- `GET /api/v1/status` — API, storage, and module availability.
- `POST /api/v1/research` — OpenRouter-backed equity research.
- `GET /api/v1/news` — RSS 2.0 and Atom aggregation with source attribution and heuristic sentiment.
- `POST /api/v1/scanner/import` — multipart CSV/ZIP upload of historical NSE bhavcopy data.
- `GET /api/v1/scanner?date=YYYY-MM-DD&minRelativeVolume=1.5` — relative-volume scan against up to five earlier imported sessions.

## PostgreSQL persistence

Set `DATABASE_URL` to enable PostgreSQL. Startup connects with a short timeout, applies the idempotent schema, and restores historical scanner rows into the scanner cache. Imports are written in a transaction using an upsert keyed by trade date and symbol; a failed database write returns an error and does not update the in-memory cache. Re-importing a date replaces that symbol's values.

Schema migration: `migrations/001_bhavcopy.sql`. The server applies the same initial schema automatically. Leave `DATABASE_URL` unset to use the in-memory development store.

## Authentication and portfolio ownership

Set `JWT_SECRET` to a random value of at least 32 characters. Authentication requires PostgreSQL. Registration is closed unless `REGISTRATION_INVITE_CODE` is configured; send the matching value in the `X-Registration-Invite` header to `POST /api/v1/auth/register`. Passwords must be 12-128 characters and are stored as salted PBKDF2-HMAC-SHA256 hashes. Login returns a 12-hour HS256 bearer token. Use `Authorization: Bearer <token>` for `GET /api/v1/auth/me` and all portfolio routes. Portfolio ownership is derived from the verified token subject; client-supplied workspace IDs are ignored. Tokens are stateless, so logout is performed by discarding the token client-side.

Routes: `POST /api/v1/auth/register`, `POST /api/v1/auth/login`, `GET /api/v1/auth/me`, plus authenticated holdings and alert CRUD routes. Keep the JWT secret and registration invite private, use HTTPS, and rotate the JWT secret to invalidate all active sessions. Registration is intentionally invite-only; there is no public account creation by default.

Alert rules remain stored but are not evaluated or sent as notifications until ICICI Breeze market data is implemented in V6. Live quotes and market data belong to Breeze; no separate live NSE feed is planned.

## Configuration

- `ADDR` (default `:8080`)
- `FRONTEND_ORIGIN` (optional exact CORS origin)
- `DATABASE_URL` (optional PostgreSQL connection string)
- `OPENROUTER_API_KEY`, `OPENROUTER_MODEL`
- `NEWS_RSS_URLS` (comma-separated HTTP(S) feed URLs)

News sentiment is a simple keyword heuristic, not verified financial analysis. No separate live NSE data feed is planned: live quotes and market data belong to ICICI Breeze in V6.0. Live broker orders must remain disabled until the Breeze session lifecycle and order safeguards are verified.
