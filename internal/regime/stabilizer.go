package regime

import (
	"sync"
	"time"
)

// Stabilizer debounces regime changes (hysteresis). A newly observed regime is
// adopted only after it has been observed continuously for a confirmation
// window; until then the previously adopted regime is kept.
//
// The window is asymmetric, in keeping with capital preservation: a move
// toward a more defensive regime (BULL→SIDEWAYS→BEAR) confirms quickly, a move
// toward risk-on confirms slowly. Without this, a classifier sitting on a
// threshold flips every evaluation and every downstream confidence swings.
type Stabilizer struct {
	mu         sync.Mutex
	riskOff    time.Duration
	riskOn     time.Duration
	current    Regime
	currentCf  float64
	candidate  Regime
	candidateT time.Time
}

// NewStabilizer returns a stabilizer with the given confirmation windows.
// Zero windows disable debouncing in that direction.
func NewStabilizer(riskOff, riskOn time.Duration) *Stabilizer {
	return &Stabilizer{riskOff: riskOff, riskOn: riskOn}
}

// regimeRank orders regimes from defensive to risk-on.
func regimeRank(r Regime) int {
	switch r {
	case RegimeBear:
		return 0
	case RegimeSideways:
		return 1
	case RegimeBull:
		return 2
	}
	return -1
}

// StabilizedRegime is the outcome of one Apply call.
type StabilizedRegime struct {
	Regime     Regime
	Confidence float64
	Pending    Regime    // observed regime awaiting confirmation; "" when none
	PendingAt  time.Time // when Pending was first observed
}

// Apply feeds one observation taken at now and returns the regime to publish.
//
//   - Nothing adopted yet (or UNKNOWN adopted): adopt the observation at once.
//   - Observation UNKNOWN: keep the adopted regime — a data gap is not a
//     regime change; consumers gate on the context timestamp for staleness.
//   - Observation equals the adopted regime: refresh its confidence, cancel
//     any pending candidate.
//   - Otherwise: start (or continue) timing the candidate; adopt it once it
//     has been observed for the window that applies to its direction.
func (s *Stabilizer) Apply(now time.Time, observed Regime, confidence float64) StabilizedRegime {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.current == "" || s.current == RegimeUnknown {
		s.adopt(observed, confidence)
		return s.result()
	}
	if observed == RegimeUnknown || observed == "" {
		return s.result()
	}
	if observed == s.current {
		s.currentCf = confidence
		s.candidate = ""
		return s.result()
	}
	if observed != s.candidate {
		s.candidate = observed
		s.candidateT = now
	}
	window := s.riskOn
	if regimeRank(observed) < regimeRank(s.current) {
		window = s.riskOff
	}
	if now.Sub(s.candidateT) >= window {
		s.adopt(observed, confidence)
	}
	return s.result()
}

func (s *Stabilizer) adopt(r Regime, cf float64) {
	s.current = r
	s.currentCf = cf
	s.candidate = ""
	s.candidateT = time.Time{}
}

func (s *Stabilizer) result() StabilizedRegime {
	return StabilizedRegime{
		Regime:     s.current,
		Confidence: s.currentCf,
		Pending:    s.candidate,
		PendingAt:  s.candidateT,
	}
}
