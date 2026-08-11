// Package sentiment provides market-sentiment gauges for the context service.
//
// CNNFetcher is the real source: it reads the CNN Fear & Greed index, a
// composite that already subsumes put/call. StubFetcher remains as the no-op
// fallback; consumers treat unavailable sentiment as a no-op, exactly like
// macro signals when FRED is down.
//
// Sources not wired, in value order:
//   - CBOE put/call — low marginal value (inside Fear & Greed). LOW.
//   - AAII bull/bear — weekly, membership-gated, no clean free API. LOW.
package sentiment

// Signals holds market-sentiment gauges. Available is false until a real source
// is wired; when false all other fields are zero and consumers skip sentiment.
type Signals struct {
	FearGreed      float64 `json:"fear_greed"`       // 0..100 (CNN); 0 = extreme fear, 100 = extreme greed
	FearGreedLabel string  `json:"fear_greed_label"` // EXTREME_FEAR .. EXTREME_GREED
	PutCall        float64 `json:"put_call"`         // CBOE equity put/call ratio
	AAIIBullBear   float64 `json:"aaii_bull_bear"`   // AAII bull-minus-bear spread (percentage points)
	Source         string  `json:"source"`           // which fetcher populated this ("" when none)
	Available      bool    `json:"available"`
}

// Fetcher is the interface a real sentiment source implements. Keeping consumers
// behind this interface lets a real fetcher replace the stub without any change
// to the service or the market:context contract.
type Fetcher interface {
	Fetch() (Signals, error)
}

// StubFetcher is a permissive placeholder that always reports sentiment as
// unavailable. CNNFetcher is the real source.
type StubFetcher struct{}

// NewStubFetcher returns a StubFetcher.
func NewStubFetcher() *StubFetcher { return &StubFetcher{} }

// Fetch returns unavailable sentiment.
//
// TODO(C7): remaining sources — CBOE put/call and AAII, only if a stable free
// source materialises; both are low marginal value for a small account today.
// CNN Fear & Greed is implemented by CNNFetcher.
func (StubFetcher) Fetch() (Signals, error) {
	return Signals{Available: false}, nil
}

// Fear & Greed label bands (CNN convention).
const (
	LabelExtremeFear  = "EXTREME_FEAR"
	LabelFear         = "FEAR"
	LabelNeutral      = "NEUTRAL"
	LabelGreed        = "GREED"
	LabelExtremeGreed = "EXTREME_GREED"
)

// ClassifyFearGreed maps a 0..100 score to CNN's label bands.
func ClassifyFearGreed(v float64) string {
	switch {
	case v >= 75:
		return LabelExtremeGreed
	case v >= 55:
		return LabelGreed
	case v > 45:
		return LabelNeutral
	case v > 25:
		return LabelFear
	default:
		return LabelExtremeFear
	}
}
