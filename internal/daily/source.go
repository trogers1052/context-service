package daily

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// dailyClosesSQL rebuilds regular-session daily closes from the 1-minute
// table. It deliberately does NOT read the ohlcv_1day continuous aggregate:
// that aggregate is materialized-only and depends on TimescaleDB background
// jobs, which can silently stop refreshing. ohlcv_1min is the source of truth.
//
// The bucket is the New York calendar day; only 09:30–16:00 ET bars count, so
// pre/after-market prints never become a "close". The newest bucket may be
// today's still-forming session, which keeps the regime responsive to a
// same-day break of the 200-day average (the stabilizer debounces it).
const dailyClosesSQL = `
SELECT time_bucket('1 day', time, 'America/New_York') AS day,
       last(close, time) AS close
FROM ohlcv_1min
WHERE symbol = $1
  AND time >  $2::timestamptz - make_interval(days => $3)
  AND time <= $2::timestamptz
  AND (time AT TIME ZONE 'America/New_York')::time >= '09:30'
  AND (time AT TIME ZONE 'America/New_York')::time <  '16:00'
GROUP BY day
ORDER BY day ASC`

// Source reads daily closes from TimescaleDB. A nil *Source is valid: every
// method reports "disabled" so the caller falls back to intraday indicators.
type Source struct {
	pool         *pgxpool.Pool
	lookbackDays int
}

// New connects to TimescaleDB. Returns (nil, nil) when connString is empty.
// lookbackDays is calendar days of history to load; it must cover 200 trading
// sessions plus warm-up (≈ 300 calendar days); smaller values are raised.
func New(ctx context.Context, connString string, lookbackDays int) (*Source, error) {
	if connString == "" {
		return nil, nil
	}
	if lookbackDays < 300 {
		lookbackDays = 300
	}
	cfg, err := pgxpool.ParseConfig(connString)
	if err != nil {
		return nil, fmt.Errorf("parse timescale dsn: %w", err)
	}
	cfg.MaxConns = 2 // two symbols, refreshed every few minutes
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("connect timescale: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping timescale: %w", err)
	}
	return &Source{pool: pool, lookbackDays: lookbackDays}, nil
}

// Closes returns regular-session daily closes for symbol, oldest first, using
// bars at or before asOf (the service clock, so replay stays point-in-time),
// plus the date of the newest bar.
func (s *Source) Closes(ctx context.Context, symbol string, asOf time.Time) ([]float64, time.Time, error) {
	if s == nil || s.pool == nil {
		return nil, time.Time{}, nil
	}
	rows, err := s.pool.Query(ctx, dailyClosesSQL, symbol, asOf, s.lookbackDays)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer rows.Close()

	var closes []float64
	var last time.Time
	for rows.Next() {
		var day time.Time
		var c float64
		if err := rows.Scan(&day, &c); err != nil {
			return nil, time.Time{}, err
		}
		closes = append(closes, c)
		last = day
	}
	return closes, last, rows.Err()
}

// Close releases the pool. Safe on a nil Source.
func (s *Source) Close() {
	if s != nil && s.pool != nil {
		s.pool.Close()
	}
}
