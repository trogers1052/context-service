// Package daily derives DAILY-timeframe regime indicators for the index ETFs.
//
// Why this exists: the stock.indicators stream is computed from 1-minute bars,
// so its "SMA_200" is a 200-minute average and its RSI/MACD describe the last
// few minutes. Classifying the market regime from those values made the regime
// flip BULL/SIDEWAYS/BEAR a dozen-plus times per session. A market regime is a
// daily-timeframe concept, so this package rebuilds daily closes from the
// 1-minute table and computes the indicators the detector expects on them.
package daily

import (
	"math"

	"github.com/trogers1052/context-service/internal/regime"
)

// Minimum closes needed for each indicator.
const (
	minForSMA200 = 200
	minForMACD   = 26 + 9 // slow EMA seed + signal EMA seed
	minForRSI    = 14 + 1
)

// Compute returns daily indicators for symbol from closes ordered oldest →
// newest (the last element may be today's still-forming bar). Indicators that
// lack enough history are left at zero, which the detector already treats as
// "missing". Returns nil when closes is empty.
func Compute(symbol string, closes []float64) *regime.Indicators {
	if len(closes) == 0 {
		return nil
	}
	ind := &regime.Indicators{
		Symbol: symbol,
		Close:  closes[len(closes)-1],
		SMA20:  sma(closes, 20),
		SMA50:  sma(closes, 50),
		SMA200: sma(closes, 200),
		RSI14:  rsiWilder(closes, 14),
	}
	if len(closes) >= minForMACD {
		macdLine, signal := macd(closes, 12, 26, 9)
		ind.MACD = macdLine
		ind.MACDSignal = signal
		ind.MACDHistogram = macdLine - signal
	}
	return ind
}

// sma is the simple mean of the last n closes, or 0 when fewer than n exist.
func sma(closes []float64, n int) float64 {
	if n <= 0 || len(closes) < n {
		return 0
	}
	sum := 0.0
	for _, c := range closes[len(closes)-n:] {
		sum += c
	}
	return sum / float64(n)
}

// emaSeries returns the EMA of values with period n, seeded by the SMA of the
// first n values. out[i] is valid for i >= n-1; earlier entries are NaN.
func emaSeries(values []float64, n int) []float64 {
	out := make([]float64, len(values))
	for i := range out {
		out[i] = math.NaN()
	}
	if len(values) < n {
		return out
	}
	seed := 0.0
	for _, v := range values[:n] {
		seed += v
	}
	prev := seed / float64(n)
	out[n-1] = prev
	k := 2.0 / float64(n+1)
	for i := n; i < len(values); i++ {
		prev = values[i]*k + prev*(1-k)
		out[i] = prev
	}
	return out
}

// macd returns the latest MACD line (EMA fast − EMA slow) and its signal line
// (EMA of the MACD line). Caller guarantees len(closes) >= slow+signal.
func macd(closes []float64, fast, slow, signal int) (float64, float64) {
	f := emaSeries(closes, fast)
	s := emaSeries(closes, slow)
	line := make([]float64, 0, len(closes)-slow+1)
	for i := slow - 1; i < len(closes); i++ {
		line = append(line, f[i]-s[i])
	}
	sig := emaSeries(line, signal)
	return line[len(line)-1], sig[len(sig)-1]
}

// rsiWilder is the 14-period RSI with Wilder smoothing, or 0 when there is not
// enough history. A series with no losses returns 100.
func rsiWilder(closes []float64, n int) float64 {
	if len(closes) < n+1 {
		return 0
	}
	var gain, loss float64
	for i := 1; i <= n; i++ {
		d := closes[i] - closes[i-1]
		if d > 0 {
			gain += d
		} else {
			loss -= d
		}
	}
	avgGain, avgLoss := gain/float64(n), loss/float64(n)
	for i := n + 1; i < len(closes); i++ {
		d := closes[i] - closes[i-1]
		g, l := 0.0, 0.0
		if d > 0 {
			g = d
		} else {
			l = -d
		}
		avgGain = (avgGain*float64(n-1) + g) / float64(n)
		avgLoss = (avgLoss*float64(n-1) + l) / float64(n)
	}
	if avgLoss == 0 {
		return 100
	}
	rs := avgGain / avgLoss
	return 100 - 100/(1+rs)
}
