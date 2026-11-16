package frankfurter

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

func newTestProvider(t *testing.T, handler http.Handler) *Provider {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	p := New(httpx.New())
	p.base = srv.URL
	return p
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRates(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/latest", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(readFixture(t, "latest.json"))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "..") {
			http.Error(w, "unexpected path "+r.URL.Path, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(readFixture(t, "hist.json"))
	})
	p := newTestProvider(t, mux)

	rates, err := p.Rates(context.Background(), "usd")
	if err != nil {
		t.Fatal(err)
	}
	if rates.Base != "USD" {
		t.Errorf("base = %q, want USD", rates.Base)
	}
	if rates.Date != "2026-11-13" {
		t.Errorf("date = %q, want 2026-11-13", rates.Date)
	}
	if rates.Rates["EUR"] != 0.90481 {
		t.Errorf("EUR = %v, want 0.90481", rates.Rates["EUR"])
	}
	if rates.Source != "frankfurter" {
		t.Errorf("source = %q", rates.Source)
	}
	// Prev should be the business day immediately before 2026-11-13.
	if rates.Prev["EUR"] != 0.90245 {
		t.Errorf("Prev EUR = %v, want 0.90245 (2026-11-12)", rates.Prev["EUR"])
	}
}

func TestQuotesPair(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/latest", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("base") == "EUR" {
			_, _ = w.Write([]byte(`{"amount":1.0,"base":"EUR","date":"2026-11-13","rates":{"USD":1.105}}`))
			return
		}
		_, _ = w.Write([]byte(`{"amount":1.0,"base":"USD","date":"2026-11-13","rates":{"BRL":5.6637}}`))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("base") == "EUR" {
			_, _ = w.Write([]byte(`{"rates":{"2026-11-12":{"USD":1.100},"2026-11-13":{"USD":1.105}}}`))
			return
		}
		_, _ = w.Write([]byte(`{"rates":{"2026-11-12":{"BRL":5.6169},"2026-11-13":{"BRL":5.6637}}}`))
	})
	p := newTestProvider(t, mux)

	// USD-NGN is unsupported by frankfurter and must be omitted.
	qs, err := p.Quotes(context.Background(), []string{"USD-BRL", "EUR-USD", "USD-NGN"})
	if err != nil {
		t.Fatalf("Quotes: %v", err)
	}
	if len(qs) != 2 {
		t.Fatalf("got %d quotes, want 2 (NGN omitted)", len(qs))
	}
	brl := qs[0]
	if brl.Symbol != "USD-BRL" || brl.Class != market.FX {
		t.Errorf("symbol/class = %s/%s, want USD-BRL/fx", brl.Symbol, brl.Class)
	}
	if brl.Price != 5.6637 || brl.PrevClose != 5.6169 {
		t.Errorf("price/prevClose = %v/%v", brl.Price, brl.PrevClose)
	}
	if math.Abs(brl.Change-0.0468) > 1e-9 {
		t.Errorf("change = %v, want 0.0468", brl.Change)
	}
	if brl.Currency != "BRL" || brl.MarketState != "closed" {
		t.Errorf("currency/state = %s/%s", brl.Currency, brl.MarketState)
	}
	if brl.Time.IsZero() || brl.Source != "frankfurter" {
		t.Errorf("time/source = %v/%s", brl.Time, brl.Source)
	}
	if qs[1].Symbol != "EUR-USD" || qs[1].Price != 1.105 {
		t.Errorf("second quote = %+v", qs[1])
	}
}

func TestChartWeekly(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "..") {
			http.Error(w, "unexpected path "+r.URL.Path, http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(readFixture(t, "series.json"))
	})
	p := newTestProvider(t, mux)

	c, err := p.Chart(context.Background(), "USD-BRL", market.Range1Y)
	if err != nil {
		t.Fatalf("Chart: %v", err)
	}
	if c.Interval != "1wk" {
		t.Errorf("interval = %q, want 1wk", c.Interval)
	}
	if c.Symbol != "USD-BRL" || c.Source != "frankfurter" {
		t.Errorf("symbol/source = %s/%s", c.Symbol, c.Source)
	}
	// 15 business days fold into 3 Monday-anchored weeks.
	if len(c.Candles) != 3 {
		t.Fatalf("got %d candles, want 3 weekly bars", len(c.Candles))
	}
	first := c.Candles[0]
	wantTime := time.Date(2026, 10, 26, 0, 0, 0, 0, time.UTC).Unix()
	if first.Time != wantTime {
		t.Errorf("first.Time = %d, want %d", first.Time, wantTime)
	}
	if first.Open != 5.5884 || first.High != 5.5884 || first.Low != 5.3271 || first.Close != 5.4325 {
		t.Errorf("first weekly OHLC = %v/%v/%v/%v, want 5.5884/5.5884/5.3271/5.4325",
			first.Open, first.High, first.Low, first.Close)
	}
}

func TestChartGuards(t *testing.T) {
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "should not be called", http.StatusInternalServerError)
	}))
	if _, err := p.Chart(context.Background(), "AAPL", market.Range1M); !errors.Is(err, market.ErrUnsupported) {
		t.Errorf("non-FX: err = %v, want ErrUnsupported", err)
	}
	if _, err := p.Chart(context.Background(), "USD-NGN", market.Range1M); !errors.Is(err, market.ErrNotFound) {
		t.Errorf("unsupported currency: err = %v, want ErrNotFound", err)
	}
}

func TestPrevRates(t *testing.T) {
	byDate := map[string]map[string]float64{
		"2026-11-11": {"EUR": 1.1},
		"2026-11-12": {"EUR": 1.2},
		"2026-11-13": {"EUR": 1.3},
	}
	prev := prevRates(byDate, "2026-11-13")
	if prev == nil || prev["EUR"] != 1.2 {
		t.Errorf("prev = %v, want EUR=1.2 (2026-11-12)", prev)
	}
	if prevRates(byDate, "2026-11-11") != nil {
		t.Error("no prior date should yield nil")
	}
	if prevRates(map[string]map[string]float64{}, "2026-11-13") != nil {
		t.Error("empty map should yield nil")
	}
}
