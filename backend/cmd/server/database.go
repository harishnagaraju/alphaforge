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
INSERT INTO schema_migrations(version) VALUES (1) ON CONFLICT (version) DO NOTHING;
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
