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

## Portfolio and alerts (V5 groundwork)\n\nWith PostgreSQL enabled, portfolio endpoints persist holdings and alert rules per workspace. Send an `X-Workspace-ID` header (1-80 alphanumeric, dot, underscore or hyphen characters) to every portfolio request. Holdings are upserted by workspace, symbol and exchange. Alert conditions supported: `price_above`, `price_below`, `volume_multiple`, `change_percent_above`, `change_percent_below`. Alert rules are stored and can be enabled/disabled or deleted; they are not evaluated or sent as notifications until ICICI Breeze market data is implemented in V6. The API currently has no user authentication/authorization; workspace IDs are only data partition keys, not security credentials. Do not expose these routes publicly or store real user portfolios until authentication and ownership checks are implemented.\n\n## Configuration

- `ADDR` (default `:8080`)
- `FRONTEND_ORIGIN` (optional exact CORS origin)
- `DATABASE_URL` (optional PostgreSQL connection string)
- `OPENROUTER_API_KEY`, `OPENROUTER_MODEL`
- `NEWS_RSS_URLS` (comma-separated HTTP(S) feed URLs)

News sentiment is a simple keyword heuristic, not verified financial analysis. No separate live NSE data feed is planned: live quotes and market data belong to ICICI Breeze in V6.0. Live broker orders must remain disabled until the Breeze session lifecycle and order safeguards are verified.
