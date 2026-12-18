package main

import (
 "context"
 "database/sql"
 "fmt"
 "time"

 _ "github.com/jackc/pgx/v5/stdlib"
)

func openDatabase(ctx context.Context, dsn string) (*sql.DB, error) {
 if dsn == "" { return nil, nil }
 db, err := sql.Open("pgx", dsn)
 if err != nil { return nil, err }
 db.SetMaxOpenConns(5)
 db.SetMaxIdleConns(2)
 db.SetConnMaxLifetime(30*time.Minute)
 pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
 defer cancel()
 if err := db.PingContext(pingCtx); err != nil { db.Close(); return nil, fmt.Errorf("connect PostgreSQL: %w", err) }
 if err := migrateDatabase(ctx, db); err != nil { db.Close(); return nil, err }
 return db, nil
}

func migrateDatabase(ctx context.Context, db *sql.DB) error {
 const schema = `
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
CREATE TABLE IF NOT EXISTS users (
 id BIGSERIAL PRIMARY KEY,
 email TEXT NOT NULL UNIQUE,
 password_hash TEXT NOT NULL,
 phone_e164 TEXT,
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
ALTER TABLE users ADD COLUMN IF NOT EXISTS phone_e164 TEXT;
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_phone_e164 ON users(phone_e164) WHERE phone_e164 IS NOT NULL;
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
INSERT INTO schema_migrations(version) VALUES (1) ON CONFLICT (version) DO NOTHING;
INSERT INTO schema_migrations(version) VALUES (2) ON CONFLICT (version) DO NOTHING;
INSERT INTO schema_migrations(version) VALUES (3) ON CONFLICT (version) DO NOTHING;
CREATE TABLE IF NOT EXISTS breeze_sessions (
 user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 app_key_enc BYTEA NOT NULL, secret_key_enc BYTEA NOT NULL, session_token_enc BYTEA NOT NULL,
 expires_at TIMESTAMPTZ NOT NULL, connected_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS paper_orders (
 id BIGSERIAL PRIMARY KEY, user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 symbol TEXT NOT NULL, side TEXT NOT NULL CHECK (side IN ('BUY','SELL')),
 quantity NUMERIC(20,6) NOT NULL CHECK (quantity > 0), limit_price NUMERIC(20,4) NOT NULL CHECK (limit_price > 0),
 status TEXT NOT NULL CHECK (status IN ('OPEN','FILLED','CANCELLED')),
 fill_price NUMERIC(20,4), quote_ltp NUMERIC(20,4), created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), filled_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_paper_orders_user ON paper_orders(user_id,created_at DESC);
INSERT INTO schema_migrations(version) VALUES (4) ON CONFLICT (version) DO NOTHING;
INSERT INTO schema_migrations(version) VALUES (5) ON CONFLICT (version) DO NOTHING;
CREATE TABLE IF NOT EXISTS phone_verification_otps (
 phone_e164 TEXT PRIMARY KEY,
 otp_hash BYTEA NOT NULL,
 expires_at TIMESTAMPTZ NOT NULL,
 attempts INTEGER NOT NULL DEFAULT 0,
 last_sent_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 window_started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 daily_count INTEGER NOT NULL DEFAULT 1
);
CREATE INDEX IF NOT EXISTS idx_phone_verification_expiry ON phone_verification_otps(expires_at);
CREATE TABLE IF NOT EXISTS password_reset_otps (
 user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 otp_hash BYTEA NOT NULL,
 expires_at TIMESTAMPTZ NOT NULL,
 attempts INTEGER NOT NULL DEFAULT 0,
 last_sent_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 window_started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 daily_count INTEGER NOT NULL DEFAULT 1
);
CREATE INDEX IF NOT EXISTS idx_password_reset_otp_expiry ON password_reset_otps(expires_at);
CREATE TABLE IF NOT EXISTS email_verification_otps (
 email TEXT PRIMARY KEY, otp_hash BYTEA NOT NULL, expires_at TIMESTAMPTZ NOT NULL,
 attempts INTEGER NOT NULL DEFAULT 0, last_sent_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 window_started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), daily_count INTEGER NOT NULL DEFAULT 1
);
CREATE INDEX IF NOT EXISTS idx_email_verification_expiry ON email_verification_otps(expires_at);
CREATE TABLE IF NOT EXISTS email_password_reset_otps (
 user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE, email TEXT NOT NULL,
 otp_hash BYTEA NOT NULL, expires_at TIMESTAMPTZ NOT NULL, attempts INTEGER NOT NULL DEFAULT 0,
 last_sent_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), window_started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 daily_count INTEGER NOT NULL DEFAULT 1
);
CREATE INDEX IF NOT EXISTS idx_email_password_reset_expiry ON email_password_reset_otps(expires_at);
INSERT INTO schema_migrations(version) VALUES (9) ON CONFLICT (version) DO NOTHING;
DROP TABLE IF EXISTS password_reset_tokens;
INSERT INTO schema_migrations(version) VALUES (6) ON CONFLICT (version) DO NOTHING;
INSERT INTO schema_migrations(version) VALUES (7) ON CONFLICT (version) DO NOTHING;
CREATE TABLE IF NOT EXISTS breeze_login_attempts (
 nonce_hash TEXT PRIMARY KEY, user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 app_key_enc BYTEA NOT NULL, secret_key_enc BYTEA NOT NULL, expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_breeze_login_attempt_expiry ON breeze_login_attempts(expires_at);
DELETE FROM breeze_login_attempts WHERE expires_at < NOW();
INSERT INTO schema_migrations(version) VALUES (8) ON CONFLICT (version) DO NOTHING;
/* legacy email reset table removed */
/* Email-based reset tokens are no longer used. */
`
 _, err := db.ExecContext(ctx, schema)
 if err != nil { return fmt.Errorf("apply PostgreSQL schema: %w", err) }
 return nil
}

func loadBhavcopyRows(ctx context.Context, db *sql.DB) ([]bhavcopyRow, error) {
 rows, err := db.QueryContext(ctx, `SELECT trade_date::text, symbol, series,
 open_price::float8, high_price::float8, low_price::float8, close_price::float8,
 previous_close::float8, traded_volume, traded_value::float8
 FROM bhavcopy_rows ORDER BY trade_date, symbol`)
 if err != nil { return nil, err }
 defer rows.Close()
 out := []bhavcopyRow{}
 for rows.Next() {
  var row bhavcopyRow
  if err := rows.Scan(&row.Date,&row.Symbol,&row.Series,&row.Open,&row.High,&row.Low,&row.Close,&row.PreviousClose,&row.Volume,&row.TradedValue); err != nil { return nil, err }
  out = append(out,row)
 }
 return out, rows.Err()
}

func persistBhavcopyRows(ctx context.Context, db *sql.DB, records []bhavcopyRow) error {
 if db == nil { return nil }
 tx, err := db.BeginTx(ctx,nil)
 if err != nil { return err }
 defer tx.Rollback()
 stmt, err := tx.PrepareContext(ctx, `INSERT INTO bhavcopy_rows
 (trade_date,symbol,series,open_price,high_price,low_price,close_price,previous_close,traded_volume,traded_value)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
 ON CONFLICT (trade_date,symbol) DO UPDATE SET series=EXCLUDED.series,
 open_price=EXCLUDED.open_price,high_price=EXCLUDED.high_price,low_price=EXCLUDED.low_price,
 close_price=EXCLUDED.close_price,previous_close=EXCLUDED.previous_close,
 traded_volume=EXCLUDED.traded_volume,traded_value=EXCLUDED.traded_value`)
 if err != nil { return err }
 defer stmt.Close()
 for _, row := range records {
  if _, err := stmt.ExecContext(ctx,row.Date,row.Symbol,row.Series,row.Open,row.High,row.Low,row.Close,row.PreviousClose,row.Volume,row.TradedValue); err != nil { return fmt.Errorf("persist %s %s: %w",row.Date,row.Symbol,err) }
 }
 return tx.Commit()
}
