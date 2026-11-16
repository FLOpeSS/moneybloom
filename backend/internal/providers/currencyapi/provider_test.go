package currencyapi

import (
	"context"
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

// newTestServer returns a server plus a Provider whose primary and fallback
// mirrors both point at it. The fallback path is prefixed with "/fb/".
func newTestProvider(t *testing.T, handler http.Handler) (*Provider, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	p := New(httpx.New())
	// "/primary" keeps the "@version" segment in the path (a bare host would
	// make "host@latest" parse as userinfo).
	p.primary = srv.URL + "/primary"
	p.fallback = srv.URL + "/fb/%s"
	return p, srv
}

func TestRatesFiltersCrypto(t *testing.T) {
	p, _ := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "@latest") {
			_, _ = w.Write(readFixture(t, "usd.json"))
			return
		}
		_, _ = w.Write(readFixture(t, "usd_prev.json"))
	}))

	rates, err := p.Rates(context.Background(), "USD")
	if err != nil {
		t.Fatalf("Rates: %v", err)
	}
	if rates.Base != "USD" || rates.Date != "2026-11-16" {
		t.Errorf("base/date = %s/%s", rates.Base, rates.Date)
	}
	if rates.Rates["BRL"] != 5.6653224 {
		t.Errorf("BRL = %v, want 5.6653224", rates.Rates["BRL"])
	}
	for _, code := range []string{"BTC", "ETH", "XAU"} {
		if _, ok := rates.Rates[code]; ok {
			t.Errorf("non-fiat code %s leaked into rates", code)
		}
	}
	if rates.Prev["BRL"] != 5.63 {
		t.Errorf("Prev BRL = %v, want 5.63", rates.Prev["BRL"])
	}
	if rates.Source != "currencyapi" {
		t.Errorf("source = %q", rates.Source)
	}
}

func TestFallback(t *testing.T) {
	var fallbackHit bool
	p, _ := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/fb/") {
			fallbackHit = true
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(readFixture(t, "usd.json"))
			return
		}
		http.Error(w, "primary down", http.StatusInternalServerError)
	}))

	rates, err := p.Rates(context.Background(), "USD")
	if err != nil {
		t.Fatalf("Rates: %v", err)
	}
	if !fallbackHit {
		t.Error("fallback URL was not used when primary failed")
	}
	if rates.Rates["BRL"] == 0 {
		t.Error("BRL missing from fallback response")
	}
}

func TestQuotesPair(t *testing.T) {
	p, _ := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "@latest") {
			_, _ = w.Write(readFixture(t, "usd.json"))
			return
		}
		_, _ = w.Write(readFixture(t, "usd_prev.json"))
	}))

	qs, err := p.Quotes(context.Background(), []string{"USD-NGN", "USD-BRL", "AAPL"})
	if err != nil {
		t.Fatalf("Quotes: %v", err)
	}
	if len(qs) != 2 {
		t.Fatalf("got %d quotes, want 2 (AAPL omitted)", len(qs))
	}
	ngn := qs[0]
	if ngn.Symbol != "USD-NGN" || ngn.Class != market.FX {
		t.Errorf("symbol/class = %s/%s", ngn.Symbol, ngn.Class)
	}
	if ngn.Price != 1552.1 || ngn.PrevClose != 1548.0 {
		t.Errorf("price/prev = %v/%v", ngn.Price, ngn.PrevClose)
	}
	if ngn.Currency != "NGN" || ngn.MarketState != "closed" || ngn.Source != "currencyapi" {
		t.Errorf("currency/state/source = %s/%s/%s", ngn.Currency, ngn.MarketState, ngn.Source)
	}
	if ngn.Time.IsZero() {
		t.Error("Time not parsed")
	}
	if qs[1].Symbol != "USD-BRL" || qs[1].Price != 5.6653224 {
		t.Errorf("second quote = %+v", qs[1])
	}
}

func TestChartSkips404(t *testing.T) {
	var served []string
	p, _ := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		date := extractDate(r.URL.Path)
		if date == "" {
			http.Error(w, "no date in path", http.StatusInternalServerError)
			return
		}
		if dayOfMonth(date)%2 == 0 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		served = append(served, date)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(readFixture(t, "usd.json"))
	}))

	c, err := p.Chart(context.Background(), "USD-BRL", market.Range1M)
	if err != nil {
		t.Fatalf("Chart: %v", err)
	}
	if c.Symbol != "USD-BRL" || c.Interval != "1d" {
		t.Errorf("symbol/interval = %s/%s", c.Symbol, c.Interval)
	}
	// Every 404 date must be skipped: candle count equals served (odd) dates.
	if len(c.Candles) != len(served) {
		t.Fatalf("candles = %d, served = %d (404s must be skipped)", len(c.Candles), len(served))
	}
	if len(served) == 0 || len(served) >= 31 {
		t.Fatalf("unexpected served count %d", len(served))
	}
	for i := 1; i < len(c.Candles); i++ {
		if c.Candles[i].Time <= c.Candles[i-1].Time {
			t.Fatalf("candles not ascending at %d", i)
		}
	}
	first := c.Candles[0]
	if first.Open != 5.6653224 || first.High != 5.6653224 || first.Low != 5.6653224 || first.Close != 5.6653224 {
		t.Errorf("OHLC = %v/%v/%v/%v, want all 5.6653224", first.Open, first.High, first.Low, first.Close)
	}
}

func TestSearch(t *testing.T) {
	p := New(httpx.New()) // search is local-only, no network

	cases := []struct {
		q    string
		want []string
	}{
		{"usdbrl", []string{"USD-BRL"}},
		{"brl", []string{"USD-BRL", "BRL-USD", "EUR-BRL"}},
		{"real", []string{"USD-BRL"}},
		{"eur/brl", []string{"EUR-BRL"}},
	}
	for _, c := range cases {
		rs, err := p.Search(context.Background(), c.q, 10)
		if err != nil {
			t.Fatalf("Search(%q): %v", c.q, err)
		}
		if len(rs) != len(c.want) {
			t.Fatalf("Search(%q) = %v, want %v", c.q, symbols(rs), c.want)
		}
		for i, r := range rs {
			if r.Symbol != c.want[i] || r.Class != market.FX || r.Exchange != "FX" || r.Source != "currencyapi" {
				t.Errorf("Search(%q)[%d] = %+v", c.q, i, r)
			}
		}
	}

	// Name substring matches are capped at 6.
	rs, err := p.Search(context.Background(), "peso", 20)
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) == 0 || len(rs) > 6 {
		t.Fatalf("peso matched %d results, want 1..6", len(rs))
	}
}

func TestSampleDates(t *testing.T) {
	today := time.Now().UTC().Format("2006-01-02")

	daily := sampleDates(market.Range1M)
	if len(daily) != 31 {
		t.Errorf("1m → %d dates, want 31", len(daily))
	}
	if daily[len(daily)-1] != today {
		t.Errorf("1m last = %s, want %s", daily[len(daily)-1], today)
	}

	weekly := sampleDates(market.Range1Y)
	if len(weekly) < 51 || len(weekly) > 54 {
		t.Errorf("1y → %d weekly dates, want ~52", len(weekly))
	}

	monthly := sampleDates(market.Range5Y)
	if len(monthly) != 61 { // 5 years of month starts, inclusive
		t.Errorf("5y → %d monthly dates, want 61", len(monthly))
	}

	max := sampleDates(market.RangeMax)
	if len(max) == 0 || max[0] != maxStart {
		t.Errorf("max first = %s, want %s", max[0], maxStart)
	}
}

func symbols(rs []market.SearchResult) []string {
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = r.Symbol
	}
	return out
}

// extractDate pulls the YYYY-MM-DD snapshot version out of either mirror's URL
// path ("/@2026-11-16/…" or "/fb/2026-11-16/…").
func extractDate(p string) string {
	if i := strings.Index(p, "@"); i >= 0 {
		rest := p[i+1:]
		if len(rest) >= 10 {
			return rest[:10]
		}
	}
	if i := strings.Index(p, "fb/"); i >= 0 {
		rest := p[i+3:]
		if len(rest) >= 10 {
			return rest[:10]
		}
	}
	return ""
}

func dayOfMonth(date string) int {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return -1
	}
	return t.Day()
}
