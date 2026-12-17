CREATE TABLE IF NOT EXISTS portfolio_holdings (
 id BIGSERIAL PRIMARY KEY,
 workspace_id TEXT NOT NULL,
 symbol TEXT NOT NULL,
 exchange TEXT NOT NULL DEFAULT 'NSE',
 quantity NUMERIC(20,6) NOT NULL CHECK (quantity > 0),
 average_cost NUMERIC(20,4) NOT NULL CHECK (average_cost >= 0),
 notes TEXT NOT NULL DEFAULT '',
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 UNIQUE(workspace_id, symbol, exchange)
);
CREATE INDEX IF NOT EXISTS idx_holdings_workspace ON portfolio_holdings(workspace_id, symbol);
CREATE TABLE IF NOT EXISTS portfolio_alerts (
 id BIGSERIAL PRIMARY KEY,
 workspace_id TEXT NOT NULL,
 symbol TEXT NOT NULL,
 condition TEXT NOT NULL CHECK (condition IN ('price_above','price_below','volume_multiple','change_percent_above','change_percent_below')),
 threshold NUMERIC(20,6) NOT NULL CHECK (threshold > 0),
 enabled BOOLEAN NOT NULL DEFAULT TRUE,
 note TEXT NOT NULL DEFAULT '',
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_alerts_workspace_enabled ON portfolio_alerts(workspace_id, enabled, symbol);
INSERT INTO schema_migrations(version) VALUES (2) ON CONFLICT (version) DO NOTHING;
