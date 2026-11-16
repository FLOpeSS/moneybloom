package alphavantage

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return b
}

func newTestProvider(t *testing.T, mux *http.ServeMux) *Provider {
	t.Helper()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	p := New(httpx.New(), "demo")
	p.base = srv.URL
	return p
}

func TestChartDaily(t *testing.T) {
	var outputsize string
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		outputsize = r.URL.Query().Get("outputsize")
		if r.URL.Query().Get("function") != "TIME_SERIES_DAILY" {
			t.Errorf("function = %q", r.URL.Query().Get("function"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(readFixture(t, "daily.json"))
	})
	p := newTestProvider(t, mux)

	got, err := p.Chart(context.Background(), "ibm", market.Range6M)
	if err != nil {
		t.Fatalf("Chart: %v", err)
	}
	if outputsize != "compact" {
		t.Errorf("outputsize = %q, want compact", outputsize)
	}
	if got.Interval != "1d" {
		t.Errorf("Interval = %q", got.Interval)
	}
	if got.Symbol != "IBM" {
		t.Errorf("Symbol = %q", got.Symbol)
	}
	if len(got.Candles) != 6 {
		t.Fatalf("want 6 candles, got %d", len(got.Candles))
	}
	// Ascending by time.
	for i := 1; i < len(got.Candles); i++ {
		if got.Candles[i].Time <= got.Candles[i-1].Time {
			t.Errorf("candles not ascending at %d", i)
		}
	}
	if got.Source != "alphavantage" {
		t.Errorf("Source = %q", got.Source)
	}
}

func TestChartFullOutput(t *testing.T) {
	var outputsize string
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		outputsize = r.URL.Query().Get("outputsize")
		_, _ = w.Write(readFixture(t, "daily.json"))
	})
	p := newTestProvider(t, mux)

	if _, err := p.Chart(context.Background(), "IBM", market.Range1Y); err != nil {
		t.Fatalf("Chart 1y: %v", err)
	}
	if outputsize != "full" {
		t.Errorf("1y outputsize = %q, want full", outputsize)
	}
}

func TestChartUnsupported(t *testing.T) {
	p := newTestProvider(t, http.NewServeMux())
	for _, r := range []market.Range{market.Range1D, market.Range5D} {
		if _, err := p.Chart(context.Background(), "IBM", r); !errors.Is(err, market.ErrUnsupported) {
			t.Errorf("Chart(%s) err = %v, want ErrUnsupported", r, err)
		}
	}
}

func TestChartRateLimit(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(readFixture(t, "rate_limit.json"))
	})
	p := newTestProvider(t, mux)

	if _, err := p.Chart(context.Background(), "IBM", market.Range1M); !errors.Is(err, market.ErrRateLimited) {
		t.Errorf("err = %v, want ErrRateLimited", err)
	}
}

func TestChartNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(readFixture(t, "not_found.json"))
	})
	p := newTestProvider(t, mux)

	if _, err := p.Chart(context.Background(), "NOPE", market.Range1M); !errors.Is(err, market.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestAggregateWeekly(t *testing.T) {
	// Two weeks of daily candles (Mon..Fri, Mon..Tue).
	mk := func(day string, o, h, l, c float64, v float64) market.Candle {
		tm, _ := time.Parse("2006-01-02", day)
		return market.Candle{Time: tm.UTC().Unix(), Open: o, High: h, Low: l, Close: c, Volume: v}
	}
	in := []market.Candle{
		mk("2026-01-05", 10, 12, 9, 11, 100),  // Mon
		mk("2026-01-06", 11, 13, 10, 12, 200), // Tue
		mk("2026-01-07", 12, 14, 11, 13, 300), // Wed
		mk("2026-01-08", 13, 15, 12, 14, 400), // Thu
		mk("2026-01-09", 14, 16, 13, 15, 500), // Fri
		mk("2026-01-12", 15, 17, 14, 16, 600), // Mon
		mk("2026-01-13", 16, 18, 15, 17, 700), // Tue
	}
	out := aggregateWeekly(in)
	if len(out) != 2 {
		t.Fatalf("want 2 weekly bars, got %d", len(out))
	}
	// Week 1: open 10, high 16, low 9, close 15, volume 1500.
	w1 := out[0]
	if w1.Open != 10 || w1.High != 16 || w1.Low != 9 || w1.Close != 15 || w1.Volume != 1500 {
		t.Errorf("week1 = %+v", w1)
	}
	w2 := out[1]
	if w2.Open != 15 || w2.High != 18 || w2.Low != 14 || w2.Close != 17 || w2.Volume != 1300 {
		t.Errorf("week2 = %+v", w2)
	}
}

func TestChartWeeklyAggregation(t *testing.T) {
	var gotRange string
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		gotRange = r.URL.Query().Get("outputsize")
		_, _ = w.Write(readFixture(t, "daily.json"))
	})
	p := newTestProvider(t, mux)

	c, err := p.Chart(context.Background(), "IBM", market.Range5Y)
	if err != nil {
		t.Fatalf("Chart 5y: %v", err)
	}
	if c.Interval != "1wk" {
		t.Errorf("Interval = %q, want 1wk", c.Interval)
	}
	if gotRange != "full" {
		t.Errorf("outputsize = %q, want full", gotRange)
	}
}

func TestQuotes(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("symbol") {
		case "IBM":
			_, _ = w.Write(readFixture(t, "global_quote.json"))
		default:
			_, _ = w.Write(readFixture(t, "global_quote_empty.json"))
		}
	})
	p := newTestProvider(t, mux)

	got, err := p.Quotes(context.Background(), []string{"IBM", "NOPE", "BTC-USD"})
	if err != nil {
		t.Fatalf("Quotes: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 quote, got %d", len(got))
	}
	if got[0].Symbol != "IBM" || got[0].Price == 0 {
		t.Errorf("unexpected quote %+v", got[0])
	}
	if got[0].ChangePct <= 0 {
		t.Errorf("ChangePct = %v", got[0].ChangePct)
	}
}

func TestQuotesCapsAtFive(t *testing.T) {
	var calls int
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		calls++
		_, _ = w.Write(readFixture(t, "global_quote_empty.json"))
	})
	p := newTestProvider(t, mux)

	syms := []string{"A", "B", "C", "D", "E", "F", "G"}
	if _, err := p.Quotes(context.Background(), syms); err != nil {
		t.Fatalf("Quotes: %v", err)
	}
	if calls != 5 {
		t.Errorf("want 5 calls, got %d", calls)
	}
}

func TestQuotesRateLimit(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(readFixture(t, "rate_limit_info.json"))
	})
	p := newTestProvider(t, mux)

	_, err := p.Quotes(context.Background(), []string{"IBM"})
	if !errors.Is(err, market.ErrRateLimited) {
		t.Errorf("err = %v, want ErrRateLimited", err)
	}
	if err != nil && strings.Contains(err.Error(), "demo") {
		t.Error("error should not leak the API key")
	}
}
