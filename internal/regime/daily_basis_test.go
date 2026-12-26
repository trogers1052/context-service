package regime

import (
	"testing"
	"time"

	"github.com/trogers1052/trading-go-commons/clock"
)

// Intraday stream values that read BEAR (price under the "SMA200", weak RSI,
// MACD below signal) — the noisy minute-bar picture.
func bearishIntraday(sym string, at time.Time) *Indicators {
	return &Indicators{Symbol: sym, Close: 99, SMA200: 100, RSI14: 40, MACD: -0.1, MACDSignal: 0, Timestamp: at}
}

// Daily values that read BULL on every vote.
func bullishDaily(sym string, at time.Time) *Indicators {
	return &Indicators{Symbol: sym, Close: 110, SMA50: 105, SMA200: 100, RSI14: 60, MACD: 1, MACDSignal: 0.5, Timestamp: at}
}

func newDetectorAt(now time.Time) (*Detector, *clock.ManualClock) {
	clk := clock.Manual(now)
	return NewDetectorWithClock([]string{"SPY", "QQQ"}, nil, clk), clk
}

func TestDetector_PrefersFreshDailyIndicators(t *testing.T) {
	now := time.Date(2026, 12, 24, 16, 0, 0, 0, time.UTC)
	d, _ := newDetectorAt(now)
	for _, s := range []string{"SPY", "QQQ"} {
		d.UpdateIndicators(bearishIntraday(s, now))
		d.SetDailyIndicators(bullishDaily(s, now))
	}
	ctx := d.GetMarketContext()
	if ctx.Regime != RegimeBull || ctx.RegimeBasis != "daily" {
		t.Fatalf("fresh daily data should drive the regime: got %s on %q basis", ctx.Regime, ctx.RegimeBasis)
	}
	if ctx.SP500Trend == nil || ctx.SP500Trend.SMA200 != 100 || !ctx.SP500Trend.Above200 || ctx.SP500Trend.CrossState != CrossGolden {
		t.Fatalf("S&P trend should come from daily SPY, got %+v", ctx.SP500Trend)
	}
}

func TestDetector_FallsBackToIntradayWhenDailyStale(t *testing.T) {
	now := time.Date(2026, 12, 24, 16, 0, 0, 0, time.UTC)
	d, clk := newDetectorAt(now)
	for _, s := range []string{"SPY", "QQQ"} {
		d.SetDailyIndicators(bullishDaily(s, now))
		d.UpdateIndicators(bearishIntraday(s, now))
	}
	clk.Advance(DailyMaxAge + time.Minute)
	ctx := d.GetMarketContext()
	if ctx.Regime != RegimeBear || ctx.RegimeBasis != "intraday" {
		t.Fatalf("stale daily data must be ignored: got %s on %q basis", ctx.Regime, ctx.RegimeBasis)
	}
}

func TestDetector_DailyWithoutSMA200IsIgnored(t *testing.T) {
	now := time.Date(2026, 12, 24, 16, 0, 0, 0, time.UTC)
	d, _ := newDetectorAt(now)
	for _, s := range []string{"SPY", "QQQ"} {
		short := bullishDaily(s, now)
		short.SMA200 = 0 // fewer than 200 daily bars
		d.SetDailyIndicators(short)
		d.UpdateIndicators(bearishIntraday(s, now))
	}
	if ctx := d.GetMarketContext(); ctx.RegimeBasis != "intraday" {
		t.Fatalf("daily data without a 200-day SMA should not be used, basis %q", ctx.RegimeBasis)
	}
}

func TestDetector_MixedBasisReportsIntraday(t *testing.T) {
	now := time.Date(2026, 12, 24, 16, 0, 0, 0, time.UTC)
	d, _ := newDetectorAt(now)
	d.SetDailyIndicators(bullishDaily("SPY", now))
	d.UpdateIndicators(bearishIntraday("SPY", now))
	d.UpdateIndicators(bearishIntraday("QQQ", now)) // no daily QQQ
	if ctx := d.GetMarketContext(); ctx.RegimeBasis != "intraday" {
		t.Fatalf("if either symbol fell back, basis should say intraday, got %q", ctx.RegimeBasis)
	}
}

func TestDetector_DailySPYAloneIsSufficientData(t *testing.T) {
	now := time.Date(2026, 12, 24, 16, 0, 0, 0, time.UTC)
	d, _ := newDetectorAt(now)
	if d.HasSufficientData() {
		t.Fatal("empty detector should not have sufficient data")
	}
	d.SetDailyIndicators(bullishDaily("SPY", now))
	if !d.HasSufficientData() {
		t.Fatal("fresh daily SPY should be sufficient")
	}
}
