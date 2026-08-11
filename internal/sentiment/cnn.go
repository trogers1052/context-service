package sentiment

import (
	"context"
	"time"

	cnnfag "github.com/wildsurfer/cnn-fear-and-greed-parse/v2"
)

// CNNFetcher fetches the CNN Fear & Greed index through
// github.com/wildsurfer/cnn-fear-and-greed-parse, a zero-dependency client
// for the JSON endpoint named in the TODO(C7) plan.
type CNNFetcher struct {
	// Timeout bounds each request. The Fetcher interface has no context
	// parameter, so the bound lives here.
	Timeout time.Duration
}

// NewCNNFetcher returns a CNNFetcher with a 10-second timeout.
func NewCNNFetcher() *CNNFetcher { return &CNNFetcher{Timeout: 10 * time.Second} }

// Fetch returns the current Fear & Greed score. On error it reports sentiment
// as unavailable; the caller already treats that as a no-op, exactly like the
// stub.
func (f *CNNFetcher) Fetch() (Signals, error) {
	ctx, cancel := context.WithTimeout(context.Background(), f.Timeout)
	defer cancel()

	res, err := cnnfag.Get(ctx)
	if err != nil {
		return Signals{Available: false}, err
	}
	return Signals{
		FearGreed:      res.Score,
		FearGreedLabel: ClassifyFearGreed(res.Score),
		Source:         "cnn",
		Available:      true,
	}, nil
}
