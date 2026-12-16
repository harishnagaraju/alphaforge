# AlphaForge API

Go HTTP API backed by PostgreSQL. Configure environment from `.env.example` (never commit secrets), then run `docker compose --env-file .env -f deployments/docker-compose.yml up --build` from this directory.

Routes:
- `GET /health`, `GET /api/v1/status`
- `POST /api/v1/auth/register`, `POST /api/v1/auth/login`
- `POST /api/v1/scanner/import` multipart `file` CSV or ZIP; `GET /api/v1/scanner?date=YYYY-MM-DD`; `GET /api/v1/scanner/history?symbol=...`
- `POST /api/v1/research` JSON `{"symbol":"...","question":"..."}`
- `POST /api/v1/news/refresh`, `GET /api/v1/news`
- `GET/POST /api/v1/portfolio`
- `GET/POST /api/v1/alerts`, `POST /api/v1/alerts/check`
- `GET/POST /api/v1/paper/orders`

All functional routes require a bearer token. Market data is historical bhavcopy only. RSS sentiment is a transparent keyword score and is not verified analysis. Paper fills use the latest imported daily close and never reach a broker. Live broker orders and live NSE data are deliberately disabled; V7.0 remains deferred.
