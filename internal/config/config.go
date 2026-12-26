package config

import (
	"fmt"
	"time"

	"github.com/trogers1052/trading-go-commons/env"
)

// Config holds all configuration for the context service
type Config struct {
	// Kafka configuration
	KafkaBrokers  []string
	InputTopic    string // stock.indicators
	OutputTopic   string // market.context
	ConsumerGroup string

	// Redis configuration
	RedisHost     string
	RedisPort     int
	RedisPassword string
	RedisDB       int
	ContextKey    string // market:context

	// Regime detection symbols
	RegimeSymbols []string // SPY, QQQ
	SectorSymbols []string // XLK, XLF, XLE, etc.

	// Macro enrichment (optional)
	FREDAPIKey string // FRED API key for VIX + HY spread fetching; empty disables macro signals

	// FREDBaseURL overrides the FRED endpoint. Empty means the live API.
	// A replay points this at a stub serving historical series, so that
	// replaying 2021 does not classify regimes from today's macro data.
	FREDBaseURL string

	// Capital-temperature history (optional). Empty TimescaleDSN disables it —
	// the service still runs and publishes, just without banked history or
	// temperature derivatives.
	TimescaleDSN string

	// HistoryEnabled gates capital-temperature history separately from the
	// TimescaleDB connection, so a deployment can give the service database
	// access for the daily regime without also banking history (whose
	// derivatives feed downstream sizing). Default true keeps prior behaviour.
	HistoryEnabled bool

	// Daily regime (needs TimescaleDSN). Classifies the regime on daily bars
	// rebuilt from ohlcv_1min instead of the 1-minute indicator stream.
	DailyRegimeEnabled bool
	DailyRefresh       time.Duration // how often to recompute daily indicators
	DailyLookbackDays  int           // calendar days of 1-min history to load

	// Regime hysteresis: how long a new regime must persist before adoption.
	// Risk-off (toward BEAR) confirms faster than risk-on (toward BULL).
	RegimeConfirmRiskOff time.Duration
	RegimeConfirmRiskOn  time.Duration

	// Service configuration
	LogLevel string
}

// Load creates a Config from environment variables
func Load() *Config {
	return &Config{
		KafkaBrokers:  env.StringSliceRaw("KAFKA_BROKERS", []string{"localhost:9092"}, ","),
		InputTopic:    env.String("KAFKA_INPUT_TOPIC", "stock.indicators"),
		OutputTopic:   env.String("KAFKA_OUTPUT_TOPIC", "market.context"),
		ConsumerGroup: env.String("KAFKA_CONSUMER_GROUP", "context-service"),

		RedisHost:     env.String("REDIS_HOST", "localhost"),
		RedisPort:     env.Int("REDIS_PORT", 6379),
		RedisPassword: env.String("REDIS_PASSWORD", ""),
		RedisDB:       env.Int("REDIS_DB", 0),
		ContextKey:    env.String("REDIS_CONTEXT_KEY", "market:context"),

		RegimeSymbols: env.StringSliceRaw("REGIME_SYMBOLS", []string{"SPY", "QQQ"}, ","),
		SectorSymbols: env.StringSliceRaw("SECTOR_SYMBOLS", []string{
			"XLK", "XLF", "XLE", "XLV", "XLI", "XLY", "XLP", "XLU",
			"XLB", "GDX", "GLD", "XME", "URA", "SIL", "REMX",
		}, ","),

		FREDAPIKey:  env.String("FRED_API_KEY", ""),
		FREDBaseURL: env.String("FRED_BASE_URL", ""),

		TimescaleDSN:   buildTimescaleDSN(),
		HistoryEnabled: env.Bool("CAPITAL_TEMPERATURE_HISTORY", true),

		DailyRegimeEnabled: env.Bool("DAILY_REGIME_ENABLED", true),
		DailyRefresh:       time.Duration(env.Int("DAILY_REGIME_REFRESH_MINUTES", 10)) * time.Minute,
		DailyLookbackDays:  env.Int("DAILY_REGIME_LOOKBACK_DAYS", 420),

		RegimeConfirmRiskOff: time.Duration(env.Int("REGIME_CONFIRM_RISK_OFF_MINUTES", 15)) * time.Minute,
		RegimeConfirmRiskOn:  time.Duration(env.Int("REGIME_CONFIRM_RISK_ON_MINUTES", 60)) * time.Minute,

		LogLevel: env.String("LOG_LEVEL", "info"),
	}
}

// buildTimescaleDSN assembles a pgx keyword/value DSN from TIMESCALE_* env vars.
// Returns "" when TIMESCALE_HOST is unset, which disables history (opt-in).
// Keyword/value form avoids URL-encoding issues with special characters in the
// password.
func buildTimescaleDSN() string {
	host := env.String("TIMESCALE_HOST", "")
	if host == "" {
		return ""
	}
	return fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		host,
		env.Int("TIMESCALE_PORT", 5433),
		env.String("TIMESCALE_USER", "ingestor"),
		env.String("TIMESCALE_PASSWORD", ""),
		env.String("TIMESCALE_DB", "stock_db"),
		env.String("TIMESCALE_SSLMODE", "disable"),
	)
}
