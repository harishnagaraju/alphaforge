CREATE TABLE IF NOT EXISTS breeze_sessions (
 user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 app_key_enc BYTEA NOT NULL,
 secret_key_enc BYTEA NOT NULL,
 session_token_enc BYTEA NOT NULL,
 expires_at TIMESTAMPTZ NOT NULL,
 connected_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS paper_orders (
 id BIGSERIAL PRIMARY KEY,
 user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 symbol TEXT NOT NULL,
 side TEXT NOT NULL CHECK (side IN ('BUY','SELL')),
 quantity NUMERIC(20,6) NOT NULL CHECK (quantity > 0),
 limit_price NUMERIC(20,4) NOT NULL CHECK (limit_price > 0),
 status TEXT NOT NULL CHECK (status IN ('OPEN','FILLED','CANCELLED')),
 fill_price NUMERIC(20,4),
 quote_ltp NUMERIC(20,4),
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 filled_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_paper_orders_user ON paper_orders(user_id,created_at DESC);
