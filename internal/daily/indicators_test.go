package daily

import (
	"math"
	"testing"
)

func near(a, b, tol float64) bool { return math.Abs(a-b) <= tol }

func ramp(n int, start, step float64) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = start + float64(i)*step
	}
	return out
}

func TestCompute_EmptyReturnsNil(t *testing.T) {
	if Compute("SPY", nil) != nil {
		t.Fatal("Compute(nil) should return nil")
	}
}

func TestCompute_ShortHistoryLeavesIndicatorsMissing(t *testing.T) {
	ind := Compute("SPY", ramp(100, 100, 1))
	if ind.SMA200 != 0 {
		t.Errorf("SMA200 with 100 bars should be 0 (missing), got %v", ind.SMA200)
	}
	if ind.SMA50 == 0 || ind.RSI14 == 0 || ind.MACD == 0 {
		t.Errorf("SMA50/RSI/MACD should be computed from 100 bars: %+v", ind)
	}
}

func TestSMA(t *testing.T) {
	c := ramp(250, 1, 1)                             // 1..250
	if got := sma(c, 200); !near(got, 150.5, 1e-9) { // mean of 51..250
		t.Errorf("sma200 = %v, want 150.5", got)
	}
	if got := sma(c, 20); !near(got, 240.5, 1e-9) {
		t.Errorf("sma20 = %v, want 240.5", got)
	}
}

func TestRSI_Extremes(t *testing.T) {
	if got := rsiWilder(ramp(30, 100, 1), 14); got != 100 {
		t.Errorf("RSI of a strictly rising series = %v, want 100", got)
	}
	if got := rsiWilder(ramp(30, 100, -1), 14); !near(got, 0, 1e-9) {
		t.Errorf("RSI of a strictly falling series = %v, want 0", got)
	}
	alt := make([]float64, 31)
	for i := range alt {
		alt[i] = 100 + float64(i%2) // equal up/down moves
	}
	if got := rsiWilder(alt, 14); !near(got, 50, 2) {
		t.Errorf("RSI of an alternating series = %v, want ~50", got)
	}
}

// Classic RSI worked-example closes. Hand-computed over the 14 changes:
// gains sum 3.34, losses sum 1.40 → RS = 2.3857 → RSI = 70.46. (Published
// tutorials quote 70.53 because they round the intermediate averages.)
func TestRSI_KnownValue(t *testing.T) {
	c := []float64{44.34, 44.09, 44.15, 43.61, 44.33, 44.83, 45.10, 45.42,
		45.84, 46.08, 45.89, 46.03, 45.61, 46.28, 46.28}
	if got := rsiWilder(c, 14); !near(got, 70.46, 0.01) {
		t.Errorf("RSI = %.2f, want 70.46", got)
	}
}

func TestMACD_SignOfTrend(t *testing.T) {
	up := ramp(120, 100, 0.5)
	line, sig := macd(up, 12, 26, 9)
	if line <= 0 {
		t.Errorf("MACD of an uptrend should be positive, got %v", line)
	}
	// On a constant-slope ramp the MACD line converges, so signal ≈ line.
	if !near(line, sig, 0.01) {
		t.Errorf("signal %v should converge to line %v on a linear ramp", sig, line)
	}
	down := ramp(120, 200, -0.5)
	if l, _ := macd(down, 12, 26, 9); l >= 0 {
		t.Errorf("MACD of a downtrend should be negative, got %v", l)
	}
}

func TestCompute_BullishDailyTrend(t *testing.T) {
	ind := Compute("SPY", ramp(260, 400, 1))
	if ind.Close <= ind.SMA200 || ind.RSI14 <= 50 || ind.MACD <= ind.MACDSignal-0.01 {
		t.Errorf("steady uptrend should read bullish on every vote: %+v", ind)
	}
	if ind.Symbol != "SPY" || ind.Close != 659 {
		t.Errorf("symbol/close not carried: %+v", ind)
	}
}
