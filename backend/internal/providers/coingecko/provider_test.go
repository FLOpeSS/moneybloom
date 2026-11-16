package coingecko

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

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

func fixtureHandler(t *testing.T, name, contentType string) http.Handler {
	t.Helper()
	b := readFixture(t, name)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(b)
	})
}

func TestCryptoMarkets(t *testing.T) {
	p := newTestProvider(t, fixtureHandler(t, "markets.json", "application/json"))
	assets, err := p.CryptoMarkets(context.Background(), "usd", 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(assets) != 2 {
		t.Fatalf("got %d assets, want 2", len(assets))
	}
	btc := assets[0]
	if btc.ID != "bitcoin" || btc.Symbol != "BTC" || btc.Name != "Bitcoin" {
		t.Errorf("unexpected asset: %+v", btc)
	}
	if btc.Rank != 1 || btc.Price != 64332 || btc.ChangePct != -1.75402 {
		t.Errorf("unexpected values: %+v", btc)
	}
	if btc.MarketCap != 1293900759506 || btc.Volume != 29626768292 {
		t.Errorf("unexpected market cap/volume: %+v", btc)
	}
	if len(btc.Sparkline) != 3 {
		t.Errorf("sparkline not mapped, got %v", btc.Sparkline)
	}
}

func TestCryptoChart(t *testing.T) {
	p := newTestProvider(t, fixtureHandler(t, "ohlc.json", "application/json"))
	c, err := p.CryptoChart(context.Background(), "bitcoin", 1)
	if err != nil {
		t.Fatal(err)
	}
	if c.Interval != "30m" {
		t.Errorf("interval = %q, want 30m", c.Interval)
	}
	if len(c.Candles) != 3 {
		t.Fatalf("got %d candles, want 3", len(c.Candles))
	}
	first := c.Candles[0]
	if first.Time != 1794751200 { // ms -> unix seconds
		t.Errorf("Time = %d, want 1794751200", first.Time)
	}
	if first.Open != 65557 || first.High != 65557 || first.Low != 65363 || first.Close != 65434 {
		t.Errorf("OHLC mismatch: %+v", first)
	}
	if c.Source != "coingecko" {
		t.Errorf("source = %q", c.Source)
	}
}

func TestQuotesSeedMapping(t *testing.T) {
	var ids string
	mux := http.NewServeMux()
	mux.HandleFunc("/coins/markets", func(w http.ResponseWriter, r *http.Request) {
		ids = r.URL.Query().Get("ids")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(readFixture(t, "quotes.json"))
	})
	p := newTestProvider(t, mux)

	quotes, err := p.Quotes(context.Background(), []string{"BTC-USD", "AAPL", "ETH-USD", "TSLA"})
	if err != nil {
		t.Fatal(err)
	}
	if ids != "bitcoin,ethereum" {
		t.Errorf("ids = %q, want bitcoin,ethereum", ids)
	}
	if len(quotes) != 2 {
		t.Fatalf("got %d quotes, want 2 (non-crypto symbols ignored)", len(quotes))
	}
	btc := quotes[0]
	if btc.Symbol != "BTC-USD" || btc.Class != market.Crypto {
		t.Errorf("symbol/class mismatch: %+v", btc)
	}
	if btc.Price != 64332 || btc.Change != -1148.54 || btc.ChangePct != -1.75402 {
		t.Errorf("change fields mismatch: %+v", btc)
	}
	if btc.High != 65434 || btc.Low != 63879 || btc.Volume != 29626768292 || btc.MarketCap != 1293900759506 {
		t.Errorf("ohlc/volume/cap mismatch: %+v", btc)
	}
	if btc.MarketState != "regular" || btc.Currency != "USD" || btc.Source != "coingecko" {
		t.Errorf("state/currency/source mismatch: %+v", btc)
	}
	if btc.Time.IsZero() {
		t.Error("Time not parsed")
	}
	if quotes[1].Symbol != "ETH-USD" {
		t.Errorf("second quote = %q, want ETH-USD", quotes[1].Symbol)
	}
}

func TestQuotesLazySearch(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/search", func(w http.ResponseWriter, r *http.Request) {
		if q := r.URL.Query().Get("query"); q != "HYPE" {
			t.Errorf("search query = %q, want HYPE", q)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"coins":[{"id":"hyperliquid","symbol":"HYPE","name":"Hyperliquid","market_cap_rank":10}]}`))
	})
	mux.HandleFunc("/coins/markets", func(w http.ResponseWriter, r *http.Request) {
		if ids := r.URL.Query().Get("ids"); ids != "hyperliquid" {
			t.Errorf("ids = %q, want hyperliquid", ids)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[{"id":"hyperliquid","symbol":"hype","name":"Hyperliquid","current_price":20.5,"price_change_24h":0.5,"price_change_percentage_24h":2.5,"high_24h":21.0,"low_24h":19.0,"total_volume":1000000,"market_cap":1000000000,"market_cap_rank":10,"last_updated":"2026-11-16T13:50:53.000Z"}]`))
	})
	p := newTestProvider(t, mux)

	quotes, err := p.Quotes(context.Background(), []string{"HYPE-USD"})
	if err != nil {
		t.Fatal(err)
	}
	if len(quotes) != 1 || quotes[0].Symbol != "HYPE-USD" || quotes[0].Price != 20.5 {
		t.Fatalf("unexpected quotes: %+v", quotes)
	}
}

func TestQuotesIgnoresFX(t *testing.T) {
	var searchCalls int
	mux := http.NewServeMux()
	mux.HandleFunc("/search", func(w http.ResponseWriter, r *http.Request) {
		searchCalls++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"coins":[]}`))
	})
	mux.HandleFunc("/coins/markets", func(w http.ResponseWriter, r *http.Request) {
		if ids := r.URL.Query().Get("ids"); ids != "bitcoin" {
			t.Errorf("ids = %q, want bitcoin (fiat bases must not be resolved)", ids)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(readFixture(t, "quotes.json"))
	})
	p := newTestProvider(t, mux)

	// "EUR-USD"/"GBP-USD" end in "-USD" but are FX, not crypto: skipped
	// without triggering the lazy coin-id search.
	quotes, err := p.Quotes(context.Background(), []string{"EUR-USD", "GBP-USD", "BTC-USD"})
	if err != nil {
		t.Fatal(err)
	}
	if len(quotes) != 1 || quotes[0].Symbol != "BTC-USD" {
		t.Fatalf("got %d quotes, want only BTC-USD", len(quotes))
	}
	if searchCalls != 0 {
		t.Errorf("lazy search called %d times for a fiat base, want 0", searchCalls)
	}
}

func TestChartRejectsFX(t *testing.T) {
	var searchCalls int
	mux := http.NewServeMux()
	mux.HandleFunc("/search", func(w http.ResponseWriter, r *http.Request) {
		searchCalls++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"coins":[]}`))
	})
	p := newTestProvider(t, mux)

	if _, err := p.Chart(context.Background(), "EUR-USD", market.Range1D); !errors.Is(err, market.ErrUnsupported) {
		t.Errorf("err = %v, want ErrUnsupported", err)
	}
	if searchCalls != 0 {
		t.Errorf("resolve called %d times for a fiat base, want 0", searchCalls)
	}
}

func TestChartProvider(t *testing.T) {
	var gotURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotURL = r.URL.Path + "?" + r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(readFixture(t, "ohlc.json"))
	}))
	t.Cleanup(srv.Close)
	p := New(httpx.New())
	p.base = srv.URL

	c, err := p.Chart(context.Background(), "btc-usd", market.Range5D)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(gotURL, "days=7") {
		t.Errorf("URL %q should contain days=7", gotURL)
	}
	if c.Symbol != "BTC-USD" || c.Range != market.Range5D {
		t.Errorf("symbol/range mismatch: %+v", c)
	}
	if c.Interval != "4h" {
		t.Errorf("interval = %q, want 4h", c.Interval)
	}

	_, err = p.Chart(context.Background(), "AAPL", market.Range1D)
	if !errors.Is(err, market.ErrUnsupported) {
		t.Errorf("non-crypto symbol: err = %v, want ErrUnsupported", err)
	}
}

func TestChartMax(t *testing.T) {
	var gotURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotURL = r.URL.Path + "?" + r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(readFixture(t, "ohlc.json"))
	}))
	t.Cleanup(srv.Close)
	p := New(httpx.New())
	p.base = srv.URL

	if _, err := p.Chart(context.Background(), "BTC-USD", market.RangeMax); err != nil {
		t.Fatal(err)
	}
	// days=0 ("max") maps to 365 because the public API rejects "max".
	if !strings.Contains(gotURL, "days=365") {
		t.Errorf("URL %q should contain days=365", gotURL)
	}
}

func TestSearch(t *testing.T) {
	p := newTestProvider(t, fixtureHandler(t, "search.json", "application/json"))
	rs, err := p.Search(context.Background(), "bitcoin", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 2 {
		t.Fatalf("got %d results, want 2", len(rs))
	}
	if rs[0].Symbol != "BTC-USD" || rs[0].Name != "Bitcoin" || rs[0].Class != market.Crypto {
		t.Errorf("result mismatch: %+v", rs[0])
	}
	if rs[0].Exchange != "Crypto" || rs[0].Source != "coingecko" {
		t.Errorf("exchange/source mismatch: %+v", rs[0])
	}
	if rs[1].Symbol != "BCH-USD" {
		t.Errorf("second result = %q, want BCH-USD", rs[1].Symbol)
	}
}

func TestRoundUp(t *testing.T) {
	cases := map[int]int{1: 1, 2: 7, 7: 7, 14: 14, 15: 30, 30: 30, 31: 90, 180: 180, 200: 365, 365: 365, 1000: 365}
	for in, want := range cases {
		if got := roundUp(in); got != want {
			t.Errorf("roundUp(%d) = %d, want %d", in, got, want)
		}
	}
}

func TestIntervalFor(t *testing.T) {
	cases := map[int]string{1: "30m", 2: "30m", 7: "4h", 14: "4h", 30: "4h", 90: "4d", 180: "4d", 365: "4d"}
	for in, want := range cases {
		if got := intervalFor(in); got != want {
			t.Errorf("intervalFor(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestOHLCDays(t *testing.T) {
	cases := map[int]string{0: "365", -1: "365", 1: "1", 7: "7", 200: "365", 365: "365"}
	for in, want := range cases {
		if got := ohlcDays(in); got != want {
			t.Errorf("ohlcDays(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestRangeDays(t *testing.T) {
	cases := map[market.Range]int{
		market.Range1D:  1,
		market.Range5D:  7,
		market.Range1M:  30,
		market.Range6M:  180,
		market.Range1Y:  365,
		market.Range5Y:  0,
		market.RangeMax: 0,
	}
	for r, want := range cases {
		if got := rangeDays(r); got != want {
			t.Errorf("rangeDays(%s) = %d, want %d", r, got, want)
		}
	}
}
