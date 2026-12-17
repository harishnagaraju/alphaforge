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

- `GET /health` — process health.
- `GET /api/v1/status` — API and module availability.
- `POST /api/v1/research` — OpenRouter-backed equity research. Request JSON: `{"symbol":"RELIANCE","exchange":"NSE","question":"Assess key risks"}`.
- `GET /api/v1/news` — fetch configured RSS 2.0 and Atom feeds, deduplicate items, attribute source host, and attach a transparent keyword sentiment label.\n- `POST /api/v1/scanner/import` — multipart upload of one historical NSE bhavcopy CSV or ZIP containing a CSV (`file`, optional `date=YYYY-MM-DD`). Accepts legacy NSE bhavcopy headers and stores EQ rows in memory.\n- `GET /api/v1/scanner?date=YYYY-MM-DD&minRelativeVolume=1.5` — scan an imported session against up to five previously imported sessions for the same symbol.

## Configuration

- `ADDR` (default `:8080`)
- `FRONTEND_ORIGIN` (optional exact CORS origin)
- `OPENROUTER_API_KEY`
- `OPENROUTER_MODEL` (default `google/gemini-2.5-flash`)
- `NEWS_RSS_URLS` (comma-separated trusted HTTP(S) feed URLs)

News sentiment is a simple keyword heuristic, not verified financial analysis. Feed failures are reported in `failedFeeds`; malformed feeds are skipped. Feed content is capped at 2 MiB per source and results at 100 items.

## Not implemented yet

Authentication, persistent scanner storage (current imports are memory-only), automated historical archive ingestion, database-backed holdings and alerts, paper-order ledger, and ICICI Breeze session/market-data integration are still pending. No separate live NSE data feed is planned: live quotes and market data belong to the ICICI Breeze adapter in V6.0. Live broker orders must remain disabled until the Breeze session lifecycle and order safeguards are verified. V7.0 remains deferred.
