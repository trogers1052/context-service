package sentiment_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/trogers1052/context-service/internal/sentiment"
	cnnfag "github.com/wildsurfer/cnn-fear-and-greed-parse/v2"
)

func TestStubFetcher_ReturnsUnavailable(t *testing.T) {
	s, err := sentiment.NewStubFetcher().Fetch()
	if err != nil {
		t.Fatalf("stub Fetch should not error, got %v", err)
	}
	if s.Available {
		t.Error("stub sentiment must report Available=false until a real source is wired")
	}
}

func TestClassifyFearGreed_Bands(t *testing.T) {
	cases := []struct {
		v    float64
		want string
	}{
		{0, sentiment.LabelExtremeFear},
		{25, sentiment.LabelExtremeFear},
		{26, sentiment.LabelFear},
		{45, sentiment.LabelFear},
		{46, sentiment.LabelNeutral},
		{54, sentiment.LabelNeutral},
		{55, sentiment.LabelGreed},
		{74, sentiment.LabelGreed},
		{75, sentiment.LabelExtremeGreed},
		{100, sentiment.LabelExtremeGreed},
	}
	for _, c := range cases {
		if got := sentiment.ClassifyFearGreed(c.v); got != c.want {
			t.Errorf("ClassifyFearGreed(%.0f): got %s, want %s", c.v, got, c.want)
		}
	}
}

// StubFetcher must satisfy the Fetcher interface so a real fetcher can replace it.
var _ sentiment.Fetcher = (*sentiment.StubFetcher)(nil)

// cnnTransport answers every request with a minimal Fear & Greed payload, so
// CNNFetcher can be tested without touching the network.
type cnnTransport struct{}

func (cnnTransport) RoundTrip(*http.Request) (*http.Response, error) {
	body := `{"fear_and_greed":{"score":64.4,"rating":"greed","timestamp":"2026-08-11T00:00:00Z"}}`
	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     make(http.Header),
	}, nil
}

func TestCNNFetcher_MapsScoreAndLabel(t *testing.T) {
	old := cnnfag.HTTPClient
	cnnfag.HTTPClient = &http.Client{Transport: cnnTransport{}}
	defer func() { cnnfag.HTTPClient = old }()

	s, err := sentiment.NewCNNFetcher().Fetch()
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if !s.Available {
		t.Error("Available = false, want true")
	}
	if s.FearGreed != 64.4 {
		t.Errorf("FearGreed = %v, want 64.4", s.FearGreed)
	}
	if s.FearGreedLabel != sentiment.LabelGreed {
		t.Errorf("FearGreedLabel = %s, want %s", s.FearGreedLabel, sentiment.LabelGreed)
	}
	if s.Source != "cnn" {
		t.Errorf("Source = %q, want %q", s.Source, "cnn")
	}
}

// CNNFetcher must satisfy the Fetcher interface the service consumes.
var _ sentiment.Fetcher = (*sentiment.CNNFetcher)(nil)
