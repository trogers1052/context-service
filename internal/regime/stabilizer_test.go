package regime

import (
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 24, 15, 0, 0, 0, time.UTC)

func TestStabilizer_AdoptsFirstObservationImmediately(t *testing.T) {
	s := NewStabilizer(15*time.Minute, time.Hour)
	got := s.Apply(t0, RegimeBear, 0.9)
	if got.Regime != RegimeBear || got.Confidence != 0.9 || got.Pending != "" {
		t.Fatalf("first observation should be adopted at once, got %+v", got)
	}
}

// The production failure: the raw regime flipped every minute. Rapid flips
// must never change the published regime.
func TestStabilizer_IgnoresMinuteFlapping(t *testing.T) {
	s := NewStabilizer(15*time.Minute, time.Hour)
	s.Apply(t0, RegimeSideways, 0.5)
	seq := []Regime{RegimeBear, RegimeSideways, RegimeBull, RegimeSideways, RegimeBear, RegimeSideways, RegimeBull}
	for i, r := range seq {
		got := s.Apply(t0.Add(time.Duration(i+1)*time.Minute), r, 0.6)
		if got.Regime != RegimeSideways {
			t.Fatalf("flip %d (%s) changed the published regime to %s", i, r, got.Regime)
		}
	}
}

func TestStabilizer_RiskOffConfirmsAfterShortWindow(t *testing.T) {
	s := NewStabilizer(15*time.Minute, time.Hour)
	s.Apply(t0, RegimeBull, 0.9)

	got := s.Apply(t0.Add(time.Minute), RegimeBear, 0.9)
	if got.Regime != RegimeBull || got.Pending != RegimeBear {
		t.Fatalf("BEAR should be pending, got %+v", got)
	}
	if got := s.Apply(t0.Add(15*time.Minute), RegimeBear, 0.9); got.Regime != RegimeBull {
		t.Fatalf("14 min of BEAR should not confirm yet, got %s", got.Regime)
	}
	if got := s.Apply(t0.Add(16*time.Minute), RegimeBear, 0.8); got.Regime != RegimeBear || got.Confidence != 0.8 || got.Pending != "" {
		t.Fatalf("15 min of BEAR should confirm, got %+v", got)
	}
}

func TestStabilizer_RiskOnNeedsLongerWindow(t *testing.T) {
	s := NewStabilizer(15*time.Minute, time.Hour)
	s.Apply(t0, RegimeBear, 0.9)
	s.Apply(t0.Add(time.Minute), RegimeBull, 0.7)
	if got := s.Apply(t0.Add(30*time.Minute), RegimeBull, 0.7); got.Regime != RegimeBear {
		t.Fatalf("29 min of BULL should not confirm a risk-on move, got %s", got.Regime)
	}
	if got := s.Apply(t0.Add(61*time.Minute), RegimeBull, 0.7); got.Regime != RegimeBull {
		t.Fatalf("60 min of BULL should confirm, got %s", got.Regime)
	}
}

func TestStabilizer_ReturnToCurrentCancelsCandidate(t *testing.T) {
	s := NewStabilizer(15*time.Minute, time.Hour)
	s.Apply(t0, RegimeBull, 0.9)
	s.Apply(t0.Add(time.Minute), RegimeBear, 0.9)
	got := s.Apply(t0.Add(10*time.Minute), RegimeBull, 0.85)
	if got.Pending != "" || got.Confidence != 0.85 {
		t.Fatalf("returning to BULL should cancel the candidate and refresh confidence, got %+v", got)
	}
	// The BEAR clock restarts: 15 min after the NEW first sighting, not the old one.
	s.Apply(t0.Add(11*time.Minute), RegimeBear, 0.9)
	if got := s.Apply(t0.Add(20*time.Minute), RegimeBear, 0.9); got.Regime != RegimeBull {
		t.Fatalf("candidate timer should have restarted, got %s", got.Regime)
	}
}

func TestStabilizer_ChangingCandidateRestartsTimer(t *testing.T) {
	s := NewStabilizer(15*time.Minute, time.Hour)
	s.Apply(t0, RegimeBull, 0.9)
	s.Apply(t0.Add(time.Minute), RegimeSideways, 0.5) // candidate SIDEWAYS
	s.Apply(t0.Add(10*time.Minute), RegimeBear, 0.9)  // candidate becomes BEAR
	if got := s.Apply(t0.Add(20*time.Minute), RegimeBear, 0.9); got.Regime != RegimeBull {
		t.Fatalf("BEAR first seen at +10m must not confirm at +20m, got %s", got.Regime)
	}
	if got := s.Apply(t0.Add(25*time.Minute), RegimeBear, 0.9); got.Regime != RegimeBear {
		t.Fatalf("BEAR should confirm 15m after its own first sighting, got %s", got.Regime)
	}
}

func TestStabilizer_UnknownObservationKeepsCurrent(t *testing.T) {
	s := NewStabilizer(15*time.Minute, time.Hour)
	s.Apply(t0, RegimeBull, 0.9)
	if got := s.Apply(t0.Add(time.Hour), RegimeUnknown, 0); got.Regime != RegimeBull || got.Pending != "" {
		t.Fatalf("an UNKNOWN observation (data gap) must not change or queue a regime, got %+v", got)
	}
}

func TestStabilizer_UnknownCurrentIsReplacedAtOnce(t *testing.T) {
	s := NewStabilizer(15*time.Minute, time.Hour)
	s.Apply(t0, RegimeUnknown, 0)
	if got := s.Apply(t0.Add(time.Minute), RegimeSideways, 0.5); got.Regime != RegimeSideways {
		t.Fatalf("leaving UNKNOWN should not wait for confirmation, got %s", got.Regime)
	}
}

func TestStabilizer_ZeroWindowsDisableDebounce(t *testing.T) {
	s := NewStabilizer(0, 0)
	s.Apply(t0, RegimeBull, 0.9)
	if got := s.Apply(t0.Add(time.Second), RegimeBear, 0.9); got.Regime != RegimeBear {
		t.Fatalf("zero windows should adopt immediately, got %s", got.Regime)
	}
}
