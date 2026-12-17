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

## ICICI Direct Breeze V6 and paper trading

Set `BREEZE_ENCRYPTION_KEY` to base64 encoding of 32 cryptographically random bytes. Each authenticated account supplies its own App Key, Secret Key and one-time `API_Session`. AlphaForge exchanges that value through Breeze Customer Details and encrypts the App Key, Secret Key and resulting session token with AES-256-GCM before storing them in PostgreSQL. The one-time API_Session is not persisted. Session expiry is midnight Asia/Kolkata. Broker secrets are never returned by API responses.

Authenticated routes:
- `POST /api/v1/broker/breeze/login-url` with `{"appKey":"..." }` returns the ICICI login URL.
- `POST /api/v1/broker/breeze/session` with `{"appKey":"...","secretKey":"...","apiSession":"..." }` exchanges and securely stores the session.
- `GET /api/v1/broker/breeze/status`, `DELETE /api/v1/broker/breeze/session`.
- `POST /api/v1/broker/breeze/quote` with `{"symbol":"INFY","exchange":"NSE"}` fetches a live NSE cash quote.
- `GET/POST /api/v1/paper/orders`; `POST /api/v1/paper/orders/{id}/simulate`; `DELETE /api/v1/paper/orders/{id}`.

Paper orders are limit-only and are never sent to ICICI. Simulation obtains a fresh Breeze LTP and marks an order filled at its limit price only when the limit is crossed (BUY when LTP <= limit; SELL when LTP >= limit). This is a simplified paper fill model, not exchange execution. A 90-calls-per-minute process-level guard leaves headroom under Breeze's published 100/minute cap; ICICI's 5,000/day cap still applies. Quote adapter currently supports NSE cash only. No live order placement endpoint exists.

The configured callback path `/api/icici/auth/callback` accepts the ICICI redirect and presents the one-time API_Session for copying into the authenticated AlphaForge session-exchange form. The callback page is no-store and does not persist the API_Session. Complete ICICI login and OTP, copy the value, then submit it in AlphaForge. Fully automatic callback-to-user session binding is not enabled yet. Reconnect each trading day because the session expires by midnight IST.

Alert rules remain stored but are not evaluated or delivered yet. No separate live NSE feed is planned.


## Configuration

- `ADDR` (default `:8080`)
- `FRONTEND_ORIGIN` (optional exact CORS origin)
- `DATABASE_URL` (optional PostgreSQL connection string)
- `OPENROUTER_API_KEY`, `OPENROUTER_MODEL`
- `NEWS_RSS_URLS` (comma-separated HTTP(S) feed URLs)

News sentiment is a simple keyword heuristic, not verified financial analysis. No separate live NSE data feed is planned: live quotes and market data belong to ICICI Breeze in V6.0. Live broker orders must remain disabled until the Breeze session lifecycle and order safeguards are verified.


### WhatsApp OTP password recovery

Registration phone verification uses `POST /api/v1/auth/phone/verification/request`; password recovery uses `POST /api/v1/auth/password-reset/otp/request` and `POST /api/v1/auth/password-reset/otp/verify`. New account registration requires WhatsApp verification of a mobile number in E.164 format (for example, +919876543210) before the account is created. Configure `WHATSAPP_ACCESS_TOKEN`, `WHATSAPP_PHONE_NUMBER_ID`, `WHATSAPP_OTP_TEMPLATE`, `WHATSAPP_OTP_LANGUAGE`, and `WHATSAPP_GRAPH_VERSION` for Meta WhatsApp Cloud API. The template must be an approved AUTHENTICATION template with a COPY_CODE OTP button; the sender supplies the OTP in both the body and button components. The backend uses Meta Graph API v27.0 by default. OTPs expire after 5 minutes, allow at most 3 verification attempts, and are stored as HMAC hashes. Requests are throttled per phone number; maximum 5 per 24-hour window and 60 seconds between sends. Existing accounts can add or change their recovery number after signing in: `POST /api/v1/auth/phone/link/request` sends an OTP and `POST /api/v1/auth/phone/link/verify` verifies and links it. Both routes require a bearer token; a phone number already owned by another account is rejected. `GET /api/v1/auth/me` returns the currently linked phone. No email delivery is used.


### Breeze read-only portfolio sync

With an authenticated user connected to Breeze, `GET /api/v1/broker/breeze/portfolio` reads ICICI's Funds, Demat Holdings, and Portfolio Positions endpoints. It returns selected balance fields, demat quantities, and open-position details. Bank account identifiers are intentionally excluded. The endpoint is read-only and does not transfer funds or place orders. Each sync uses three Breeze API calls; avoid frequent polling and stay within ICICI's published per-minute and daily quotas. The V6 panel displays the latest sync snapshot separately from AlphaForge's manually entered holdings and paper orders.
