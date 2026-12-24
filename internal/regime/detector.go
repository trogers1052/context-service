package regime

import (
	"log"
	"sync"
	"time"

	"github.com/trogers1052/context-service/internal/macro"
	"github.com/trogers1052/context-service/internal/sentiment"
	"github.com/trogers1052/trading-go-commons/clock"
)

// Regime represents the market regime classification
type Regime string

const (
	RegimeBull     Regime = "BULL"
	RegimeBear     Regime = "BEAR"
	RegimeSideways Regime = "SIDEWAYS"
	RegimeUnknown  Regime = "UNKNOWN"
)

// Indicators represents the technical indicators for a symbol
type Indicators struct {
	Symbol        string    `json:"symbol"`
	Close         float64   `json:"close"`
	SMA20         float64   `json:"sma_20"`
	SMA50         float64   `json:"sma_50"`
	SMA200        float64   `json:"sma_200"`
	RSI14         float64   `json:"rsi_14"`
	MACD          float64   `json:"macd"`
	MACDSignal    float64   `json:"macd_signal"`
	MACDHistogram float64   `json:"macd_histogram"`
	ATR14         float64   `json:"atr_14"`
	Volume        int64     `json:"volume"`
	VolumeSMA20   float64   `json:"volume_sma_20"`
	Timestamp     time.Time `json:"timestamp"`
}

// SymbolRegime represents the regime analysis for a single symbol
type SymbolRegime struct {
	Symbol        string  `json:"symbol"`
	Regime        Regime  `json:"regime"`
	Confidence    float64 `json:"confidence"`
	AboveSMA200   bool    `json:"above_sma_200"`
	RSIBullish    bool    `json:"rsi_bullish"`
	MACDBullish   bool    `json:"macd_bullish"`
	TrendStrength float64 `json:"trend_strength"` // % above/below SMA200
}

// MarketContext represents the overall market context
type MarketContext struct {
	Regime             Regime              `json:"regime"`
	RegimeConfidence   float64             `json:"regime_confidence"`
	SPYRegime          *SymbolRegime       `json:"spy_regime,omitempty"`
	QQQRegime          *SymbolRegime       `json:"qqq_regime,omitempty"`
	SectorStrength     map[string]float64  `json:"sector_strength,omitempty"`
	SectorLeaders      []string            `json:"sector_leaders,omitempty"`
	SectorLaggards     []string            `json:"sector_laggards,omitempty"`
	SP500Trend         *SP500Trend         `json:"sp500_trend,omitempty"`
	Breadth            *Breadth            `json:"breadth,omitempty"`
	CapitalTemperature *CapitalTemperature `json:"capital_temperature,omitempty"`
	// RegimeBasis says which timeframe the SPY/QQQ regime was classified on:
	// "daily" (normal) or "intraday" (fallback when daily bars are unavailable).
	RegimeBasis string `json:"regime_basis,omitempty"`
	// RegimeObserved is the raw classification when it differs from the
	// published (stabilized) Regime, i.e. a change awaiting confirmation.
	RegimeObserved     Regime              `json:"regime_observed,omitempty"`
	RegimePendingSince *time.Time          `json:"regime_pending_since,omitempty"`
	Sentiment          *sentiment.Signals  `json:"sentiment,omitempty"`
	MacroSignals       *macro.MacroSignals `json:"macro_signals,omitempty"`
	Timestamp          time.Time           `json:"timestamp"`
	UpdatedAt          time.Time           `json:"updated_at"`
}

// Moving-average cross states for the S&P 500 (50-day vs 200-day).
const (
	CrossGolden  = "GOLDEN"  // 50-day above 200-day
	CrossDeath   = "DEATH"   // 50-day below 200-day
	CrossNeutral = "NEUTRAL" // equal, or 50-day unavailable
)

// SP500Trend captures the S&P 500 proxy's (SPY) position relative to its key
// moving averages — the Tier-1 "primary trend" signal for the 401(k)
// break-glass. Nil when SPY data (or its 200-day SMA) is unavailable.
type SP500Trend struct {
	Close      float64 `json:"close"`
	SMA50      float64 `json:"sma_50"`
	SMA200     float64 `json:"sma_200"`
	VsSMA200   float64 `json:"vs_sma_200"` // % above (+) / below (−) the 200-day
	VsSMA50    float64 `json:"vs_sma_50"`  // % above (+) / below (−) the 50-day
	Above200   bool    `json:"above_200"`
	Above50    bool    `json:"above_50"`
	CrossState string  `json:"cross_state"` // GOLDEN | DEATH | NEUTRAL
}

// Breadth measures participation across the tracked ETF universe: the share of
// symbols trading above their 50- and 200-day moving averages. This is v1
// breadth over the ~17 regime+sector ETFs; true S&P 500 constituent breadth is
// a deferred upgrade (needs constituent-level ingestion).
type Breadth struct {
	PctAbove200 float64 `json:"pct_above_200"`
	PctAbove50  float64 `json:"pct_above_50"`
	Count       int     `json:"count"`    // symbols with valid 200-day data
	Universe    int     `json:"universe"` // total symbols considered
}

// Detector analyzes indicators to determine market regime
type Detector struct {
	mu               sync.RWMutex
	symbolIndicators map[string]*Indicators
	// dailyIndicators holds daily-timeframe indicators for the regime symbols
	// (see internal/daily). When present and fresh they are used for regime
	// classification and the S&P trend instead of the 1-minute stream.
	dailyIndicators map[string]*Indicators
	regimeSymbols   []string
	sectorSymbols   []string
	clock           clock.Clock
}

// NewDetector creates a new regime detector driven by the real system clock.
func NewDetector(regimeSymbols, sectorSymbols []string) *Detector {
	return NewDetectorWithClock(regimeSymbols, sectorSymbols, clock.System())
}

// NewDetectorWithClock creates a regime detector that stamps published context
// with clk. Under replay this is simulated time, so the Timestamp/UpdatedAt a
// consumer sees matches the bar the context was derived from — decision-engine
// gates on the age of that field, so a wall-clock stamp would make every
// replayed context look freshly minted.
func NewDetectorWithClock(regimeSymbols, sectorSymbols []string, clk clock.Clock) *Detector {
	if clk == nil {
		clk = clock.System()
	}
	return &Detector{
		symbolIndicators: make(map[string]*Indicators),
		dailyIndicators:  make(map[string]*Indicators),
		regimeSymbols:    regimeSymbols,
		sectorSymbols:    sectorSymbols,
		clock:            clk,
	}
}

// SetClock replaces the detector's clock.
//
// Intended for wiring only: the service resolves the replay clock after its
// Redis connection exists, which is later than the detector is constructed.
// Call it before the detector starts publishing.
func (d *Detector) SetClock(clk clock.Clock) {
	if clk == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.clock = clk
}

// currentClock returns the detector's clock under the read lock, so a
// concurrent SetClock during wiring is not a data race.
func (d *Detector) currentClock() clock.Clock {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.clock
}

// UpdateIndicators updates the indicators for a symbol
func (d *Detector) UpdateIndicators(indicators *Indicators) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.symbolIndicators[indicators.Symbol] = indicators
}

// GetIndicators returns the latest indicators for a symbol
func (d *Detector) GetIndicators(symbol string) *Indicators {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.symbolIndicators[symbol]
}

// DailyMaxAge is how old daily indicators may be before the detector stops
// trusting them and falls back to the intraday stream. It spans a weekend
// plus a refresh gap: the daily closes themselves only change once a session.
const DailyMaxAge = 80 * time.Hour

// SetDailyIndicators stores daily-timeframe indicators for a regime symbol.
// ind.Timestamp must be when they were computed; it drives the freshness check.
func (d *Detector) SetDailyIndicators(ind *Indicators) {
	if ind == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.dailyIndicators[ind.Symbol] = ind
}

// freshDaily returns the daily indicators for symbol if present, fresh and
// carrying a 200-day SMA; otherwise nil. Caller must NOT hold d.mu.
func (d *Detector) freshDaily(symbol string) *Indicators {
	d.mu.RLock()
	ind := d.dailyIndicators[symbol]
	clk := d.clock
	d.mu.RUnlock()
	if ind == nil || ind.SMA200 == 0 || ind.Close == 0 {
		return nil
	}
	if clk.Now().Sub(ind.Timestamp) > DailyMaxAge {
		return nil
	}
	return ind
}

// regimeAnalysis classifies symbol on daily indicators when fresh, falling
// back to the intraday stream. Returns the analysis and the basis used.
func (d *Detector) regimeAnalysis(symbol string) (*SymbolRegime, string) {
	if ind := d.freshDaily(symbol); ind != nil {
		return analyzeIndicators(symbol, ind), "daily"
	}
	return d.AnalyzeSymbol(symbol), "intraday"
}

// AnalyzeSymbol determines the regime for a single symbol from the latest
// intraday (stream) indicators.
func (d *Detector) AnalyzeSymbol(symbol string) *SymbolRegime {
	d.mu.RLock()
	indicators, exists := d.symbolIndicators[symbol]
	d.mu.RUnlock()

	if !exists || indicators == nil {
		return nil
	}
	return analyzeIndicators(symbol, indicators)
}

// analyzeIndicators classifies one symbol's regime from a set of indicators.
func analyzeIndicators(symbol string, indicators *Indicators) *SymbolRegime {

	// Reject zero-value indicators that indicate missing/incomplete data.
	// SMA200=0 would make any positive close appear "above SMA200" (bullish),
	// and RSI=0 is technically possible but extremely unlikely in practice.
	hasSMA200 := indicators.SMA200 != 0
	hasRSI := indicators.RSI14 != 0

	if !hasSMA200 {
		log.Printf("Warning: %s has SMA200=0 (likely missing data), skipping for regime classification", symbol)
	}
	if !hasRSI {
		log.Printf("Warning: %s has RSI=0 (likely missing data), skipping for regime classification", symbol)
	}

	// If both key indicators are missing, we cannot classify the regime.
	if !hasSMA200 && !hasRSI {
		return &SymbolRegime{
			Symbol:     symbol,
			Regime:     RegimeUnknown,
			Confidence: 0.0,
		}
	}

	// Check each regime condition, only counting indicators with valid data
	macdBullish := indicators.MACD > indicators.MACDSignal

	trendStrength := 0.0
	if hasSMA200 {
		trendStrength = ((indicators.Close - indicators.SMA200) / indicators.SMA200) * 100
	}

	// Count bullish signals only from valid indicators, and track how many
	// indicators actually participated so we can scale confidence correctly.
	bullishCount := 0
	validCount := 0

	if hasSMA200 {
		validCount++
		if indicators.Close > indicators.SMA200 {
			bullishCount++
		}
	}
	if hasRSI {
		validCount++
		if indicators.RSI14 > 50 {
			bullishCount++
		}
	}
	validCount++ // MACD is always available (two values, zero is a valid signal)
	if macdBullish {
		bullishCount++
	}

	var rgm Regime
	var confidence float64

	bullishRatio := float64(bullishCount) / float64(validCount)

	switch {
	case bullishRatio >= 0.8:
		rgm = RegimeBull
		confidence = 0.9
	case bullishRatio >= 0.6:
		aboveSMA200 := hasSMA200 && indicators.Close > indicators.SMA200
		if aboveSMA200 {
			rgm = RegimeBull
			confidence = 0.7
		} else {
			rgm = RegimeSideways
			confidence = 0.6
		}
	case bullishRatio >= 0.3:
		rgm = RegimeSideways
		confidence = 0.5
	default:
		rgm = RegimeBear
		confidence = 0.9
	}

	// Reduce confidence when we're missing indicators
	if validCount < 3 {
		confidence *= float64(validCount) / 3.0
	}

	return &SymbolRegime{
		Symbol:        symbol,
		Regime:        rgm,
		Confidence:    confidence,
		AboveSMA200:   hasSMA200 && indicators.Close > indicators.SMA200,
		RSIBullish:    hasRSI && indicators.RSI14 > 50,
		MACDBullish:   macdBullish,
		TrendStrength: trendStrength,
	}
}

// GetMarketContext computes the overall market context
func (d *Detector) GetMarketContext() *MarketContext {
	now := d.currentClock().Now()

	ctx := &MarketContext{
		Regime:         RegimeUnknown,
		SectorStrength: make(map[string]float64),
		Timestamp:      now,
		UpdatedAt:      now,
	}

	// Analyze SPY and QQQ — on daily bars when available (see internal/daily).
	spyRegime, spyBasis := d.regimeAnalysis("SPY")
	if spyRegime != nil {
		ctx.SPYRegime = spyRegime
		ctx.RegimeBasis = spyBasis
	}

	qqqRegime, qqqBasis := d.regimeAnalysis("QQQ")
	if qqqRegime != nil {
		ctx.QQQRegime = qqqRegime
		if ctx.RegimeBasis == "" || qqqBasis == "intraday" {
			ctx.RegimeBasis = qqqBasis // report "intraday" if either fell back
		}
	}

	// Treat UNKNOWN regime the same as missing for combination purposes
	spyUsable := spyRegime != nil && spyRegime.Regime != RegimeUnknown
	qqqUsable := qqqRegime != nil && qqqRegime.Regime != RegimeUnknown

	if spyUsable && qqqUsable {
		ctx.Regime, ctx.RegimeConfidence = d.combineRegimes(spyRegime, qqqRegime)
	} else if spyUsable {
		ctx.Regime = spyRegime.Regime
		ctx.RegimeConfidence = spyRegime.Confidence * 0.8 // Lower confidence without QQQ
	} else if qqqUsable {
		ctx.Regime = qqqRegime.Regime
		ctx.RegimeConfidence = qqqRegime.Confidence * 0.7 // Even lower without SPY
	}

	// Calculate sector strength relative to SPY
	d.calculateSectorStrength(ctx)

	// S&P 500 (SPY proxy) primary-trend signal and tracked-universe breadth.
	ctx.SP500Trend = d.computeSP500Trend()
	ctx.Breadth = d.computeBreadth()

	return ctx
}

// computeSP500Trend builds the SP500Trend from SPY's latest indicators.
// Returns nil when SPY data or its 200-day SMA is missing.
func (d *Detector) computeSP500Trend() *SP500Trend {
	// Prefer daily indicators: the stream's SMA_50/SMA_200 are minute averages.
	spy := d.freshDaily("SPY")
	if spy == nil {
		d.mu.RLock()
		spy = d.symbolIndicators["SPY"]
		d.mu.RUnlock()
	}

	if spy == nil || spy.SMA200 == 0 || spy.Close == 0 {
		return nil
	}

	t := &SP500Trend{
		Close:      spy.Close,
		SMA50:      spy.SMA50,
		SMA200:     spy.SMA200,
		VsSMA200:   ((spy.Close - spy.SMA200) / spy.SMA200) * 100,
		Above200:   spy.Close > spy.SMA200,
		CrossState: CrossNeutral,
	}

	if spy.SMA50 != 0 {
		t.VsSMA50 = ((spy.Close - spy.SMA50) / spy.SMA50) * 100
		t.Above50 = spy.Close > spy.SMA50
		switch {
		case spy.SMA50 > spy.SMA200:
			t.CrossState = CrossGolden
		case spy.SMA50 < spy.SMA200:
			t.CrossState = CrossDeath
		}
	}

	return t
}

// computeBreadth measures the share of the tracked universe (regime + sector
// symbols, de-duplicated) trading above their 50- and 200-day moving averages.
// Returns nil when no symbol has valid moving-average data.
func (d *Detector) computeBreadth() *Breadth {
	d.mu.RLock()
	defer d.mu.RUnlock()

	seen := make(map[string]bool)
	symbols := make([]string, 0, len(d.regimeSymbols)+len(d.sectorSymbols))
	for _, s := range append(append([]string{}, d.regimeSymbols...), d.sectorSymbols...) {
		if !seen[s] {
			seen[s] = true
			symbols = append(symbols, s)
		}
	}

	var above200, above50, valid200, valid50 int
	for _, sym := range symbols {
		ind := d.symbolIndicators[sym]
		if ind == nil || ind.Close == 0 {
			continue
		}
		if ind.SMA200 != 0 {
			valid200++
			if ind.Close > ind.SMA200 {
				above200++
			}
		}
		if ind.SMA50 != 0 {
			valid50++
			if ind.Close > ind.SMA50 {
				above50++
			}
		}
	}

	if valid200 == 0 && valid50 == 0 {
		return nil
	}

	b := &Breadth{Count: valid200, Universe: len(symbols)}
	if valid200 > 0 {
		b.PctAbove200 = float64(above200) / float64(valid200) * 100
	}
	if valid50 > 0 {
		b.PctAbove50 = float64(above50) / float64(valid50) * 100
	}
	return b
}

// combineRegimes combines SPY and QQQ regimes into overall market regime
func (d *Detector) combineRegimes(spy, qqq *SymbolRegime) (Regime, float64) {
	if spy == nil || qqq == nil {
		return RegimeUnknown, 0.0
	}

	// Both agree - high confidence
	if spy.Regime == qqq.Regime {
		avgConfidence := (spy.Confidence + qqq.Confidence) / 2
		return spy.Regime, avgConfidence
	}

	// Disagreement - sideways with lower confidence
	if spy.Regime == RegimeBull && qqq.Regime == RegimeBear {
		return RegimeSideways, 0.5
	}
	if spy.Regime == RegimeBear && qqq.Regime == RegimeBull {
		return RegimeSideways, 0.5
	}

	// One sideways, one directional - lean toward the directional
	if spy.Regime == RegimeSideways {
		return qqq.Regime, qqq.Confidence * 0.7
	}
	if qqq.Regime == RegimeSideways {
		return spy.Regime, spy.Confidence * 0.8 // SPY weighted higher
	}

	return RegimeSideways, 0.5
}

// calculateSectorStrength calculates relative strength of each sector vs SPY
func (d *Detector) calculateSectorStrength(ctx *MarketContext) {
	d.mu.RLock()
	spyIndicators := d.symbolIndicators["SPY"]
	d.mu.RUnlock()

	if spyIndicators == nil || spyIndicators.SMA20 == 0 {
		return
	}

	// SPY trend (price vs SMA20)
	spyTrend := (spyIndicators.Close - spyIndicators.SMA20) / spyIndicators.SMA20

	var leaders, laggards []string

	for _, sector := range d.sectorSymbols {
		d.mu.RLock()
		sectorIndicators := d.symbolIndicators[sector]
		d.mu.RUnlock()

		if sectorIndicators == nil || sectorIndicators.SMA20 == 0 {
			continue
		}

		// Sector trend (price vs SMA20)
		sectorTrend := (sectorIndicators.Close - sectorIndicators.SMA20) / sectorIndicators.SMA20

		// Relative strength = sector trend - SPY trend
		relativeStrength := (sectorTrend - spyTrend) * 100
		ctx.SectorStrength[sector] = relativeStrength

		// Classify as leader or laggard
		if relativeStrength > 1.0 {
			leaders = append(leaders, sector)
		} else if relativeStrength < -1.0 {
			laggards = append(laggards, sector)
		}
	}

	ctx.SectorLeaders = leaders
	ctx.SectorLaggards = laggards
}

// HasSufficientData checks if we have enough data to compute regime
func (d *Detector) HasSufficientData() bool {
	d.mu.RLock()
	defer d.mu.RUnlock()

	// Fresh daily SPY data is sufficient on its own.
	if daily := d.dailyIndicators["SPY"]; daily != nil && daily.SMA200 > 0 &&
		d.clock.Now().Sub(daily.Timestamp) <= DailyMaxAge {
		return true
	}

	// Otherwise need intraday SPY
	spy, hasSPY := d.symbolIndicators["SPY"]
	if !hasSPY || spy == nil {
		return false
	}

	// Need at least one key indicator (SMA200 or RSI) with non-zero data
	return spy.SMA200 > 0 || spy.RSI14 > 0
}
