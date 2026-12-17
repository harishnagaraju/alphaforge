CREATE TABLE IF NOT EXISTS schema_migrations (
  version BIGINT PRIMARY KEY,
  applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS bhavcopy_rows (
  trade_date DATE NOT NULL,
  symbol TEXT NOT NULL,
  series TEXT NOT NULL,
  open_price NUMERIC(18,4) NOT NULL,
  high_price NUMERIC(18,4) NOT NULL,
  low_price NUMERIC(18,4) NOT NULL,
  close_price NUMERIC(18,4) NOT NULL,
  previous_close NUMERIC(18,4) NOT NULL DEFAULT 0,
  traded_volume BIGINT NOT NULL,
  traded_value NUMERIC(22,4) NOT NULL DEFAULT 0,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (trade_date, symbol)
);
CREATE INDEX IF NOT EXISTS idx_bhavcopy_symbol_date ON bhavcopy_rows(symbol, trade_date DESC);
INSERT INTO schema_migrations(version) VALUES (1) ON CONFLICT (version) DO NOTHING;
