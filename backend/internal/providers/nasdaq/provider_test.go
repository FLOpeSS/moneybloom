package nasdaq

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

func loadFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return b
}

func serveJSON(w http.ResponseWriter, b []byte) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}

// newTestProvider points a Provider at a test server serving the given handler.
func newTestProvider(t *testing.T, handler http.HandlerFunc) *Provider {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	p := New(httpx.New())
	p.base = srv.URL
	p.wwwBase = srv.URL
	return p
}

func TestQuotesMapping(t *testing.T) {
	p := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/quote/watchlist" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		serveJSON(w, loadFixture(t, "watchlist_mixed.json"))
	})

	qs, err := p.Quotes(context.Background(), []string{"AAPL", "SPY"})
	if err != nil {
		t.Fatalf("Quotes: %v", err)
	}
	if len(qs) != 2 {
		t.Fatalf("got %d quotes, want 2", len(qs))
	}
	aapl := qs[0]
	if aapl.Symbol != "AAPL" || aapl.Class != market.Stock {
		t.Errorf("AAPL symbol/class = %s/%s", aapl.Symbol, aapl.Class)
	}
	if aapl.Price != 357.415 {
		t.Errorf("AAPL price = %v, want 357.415", aapl.Price)
	}
	if aapl.Change != 1.145 || aapl.ChangePct != 0.32 {
		t.Errorf("AAPL change/pct = %v/%v, want 1.145/0.32", aapl.Change, aapl.ChangePct)
	}
	if aapl.PrevClose != 354.88 || aapl.Open != 341.99 {
		t.Errorf("AAPL prevClose/open = %v/%v", aapl.PrevClose, aapl.Open)
	}
	if aapl.Volume != 40027467 {
		t.Errorf("AAPL volume = %v", aapl.Volume)
	}
	if aapl.MarketState != "pre" {
		t.Errorf("AAPL marketState = %q, want pre", aapl.MarketState)
	}
	if aapl.Time.IsZero() {
		t.Errorf("AAPL time is zero")
	}
	if aapl.Source != "nasdaq" {
		t.Errorf("AAPL source = %q", aapl.Source)
	}
	spy := qs[1]
	if spy.Symbol != "SPY" || spy.Class != market.ETF {
		t.Errorf("SPY symbol/class = %s/%s", spy.Symbol, spy.Class)
	}
	if spy.Price != 749.98 || spy.ChangePct != -0.58 {
		t.Errorf("SPY price/pct = %v/%v", spy.Price, spy.ChangePct)
	}
}

func TestQuotesClassFallback(t *testing.T) {
	// VGT is not in the etf seed, so it is first tried as stocks (missing),
	// then retried as etf where it resolves.
	p := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		classes := map[string]bool{}
		for _, sym := range r.URL.Query()["symbol"] {
			parts := strings.SplitN(sym, "|", 2)
			if len(parts) == 2 {
				classes[parts[1]] = true
			}
		}
		if classes["etf"] {
			serveJSON(w, loadFixture(t, "watchlist_vgt_etf.json"))
			return
		}
		serveJSON(w, loadFixture(t, "null.json"))
	})

	qs, err := p.Quotes(context.Background(), []string{"VGT"})
	if err != nil {
		t.Fatalf("Quotes: %v", err)
	}
	if len(qs) != 1 {
		t.Fatalf("got %d quotes, want 1", len(qs))
	}
	if qs[0].Symbol != "VGT" || qs[0].Class != market.ETF {
		t.Errorf("VGT symbol/class = %s/%s", qs[0].Symbol, qs[0].Class)
	}
	if qs[0].Price != 650 {
		t.Errorf("VGT price = %v, want 650", qs[0].Price)
	}
	// The resolved class must be remembered for subsequent calls.
	if got := p.class("VGT"); got != "etf" {
		t.Errorf("cached class for VGT = %q, want etf", got)
	}
}

func TestQuotesSkipsCryptoAndUnknown(t *testing.T) {
	p := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		serveJSON(w, loadFixture(t, "null.json"))
	})

	// BTC-USD is crypto (skipped), ZZZZZZZ is unknown (absent, no error).
	qs, err := p.Quotes(context.Background(), []string{"BTC-USD", "ZZZZZZZ"})
	if err != nil {
		t.Fatalf("Quotes: %v", err)
	}
	if len(qs) != 0 {
		t.Fatalf("got %d quotes, want 0", len(qs))
	}
}

func TestQuotesIgnoresFX(t *testing.T) {
	var called bool
	p := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		called = true
		serveJSON(w, loadFixture(t, "null.json"))
	})

	// "USD-BRL" does not contain "-USD" but is FX and must be dropped; the
	// API must not be contacted.
	qs, err := p.Quotes(context.Background(), []string{"EUR-USD", "USD-BRL"})
	if err != nil {
		t.Fatalf("Quotes: %v", err)
	}
	if len(qs) != 0 {
		t.Fatalf("got %d quotes, want 0", len(qs))
	}
	if called {
		t.Error("nasdaq must not contact the API for FX pairs")
	}
}

func TestChartRejectsFX(t *testing.T) {
	p := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("API must not be called for an FX pair")
		serveJSON(w, loadFixture(t, "null.json"))
	})
	if _, err := p.Chart(context.Background(), "EUR-USD", market.Range1M); !errors.Is(err, market.ErrUnsupported) {
		t.Errorf("err = %v, want ErrUnsupported", err)
	}
}

func TestChartIntraday(t *testing.T) {
	p := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("charttype") != "rs" {
			t.Errorf("missing charttype=rs")
		}
		serveJSON(w, loadFixture(t, "chart_intraday.json"))
	})

	c, err := p.Chart(context.Background(), "AAPL", market.Range1D)
	if err != nil {
		t.Fatalf("Chart: %v", err)
	}
	if c.Range != market.Range1D || c.Interval != "1m" {
		t.Errorf("range/interval = %s/%s", c.Range, c.Interval)
	}
	if c.PrevClose != 356.27 {
		t.Errorf("prevClose = %v, want 356.27", c.PrevClose)
	}
	if len(c.Candles) != 3 {
		t.Fatalf("got %d candles, want 3", len(c.Candles))
	}
	if c.Candles[0].Time != 1794801600 {
		t.Errorf("first candle time = %d, want 1794801600", c.Candles[0].Time)
	}
	// Ascending by time.
	for i := 1; i < len(c.Candles); i++ {
		if c.Candles[i].Time <= c.Candles[i-1].Time {
			t.Errorf("candles not ascending at index %d", i)
		}
	}
}

func TestChartDaily(t *testing.T) {
	p := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("fromdate") == "" || r.URL.Query().Get("todate") == "" {
			t.Errorf("missing fromdate/todate")
		}
		serveJSON(w, loadFixture(t, "chart_daily.json"))
	})

	c, err := p.Chart(context.Background(), "AAPL", market.Range1M)
	if err != nil {
		t.Fatalf("Chart: %v", err)
	}
	if c.PrevClose != 354.88 {
		t.Errorf("prevClose = %v, want 354.88", c.PrevClose)
	}
	if len(c.Candles) != 2 {
		t.Fatalf("got %d candles, want 2", len(c.Candles))
	}
	first := c.Candles[0]
	if first.Open != 342.67 || first.High != 343.8 || first.Low != 335.82 || first.Close != 338.32 {
		t.Errorf("first candle OHLC = %v/%v/%v/%v", first.Open, first.High, first.Low, first.Close)
	}
	if first.Volume != 64757690 {
		t.Errorf("first candle volume = %v", first.Volume)
	}
}

func TestSearch(t *testing.T) {
	p := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		serveJSON(w, loadFixture(t, "search.json"))
	})

	rs, err := p.Search(context.Background(), "apple", 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	// Crypto asset is filtered out.
	if len(rs) != 2 {
		t.Fatalf("got %d results, want 2", len(rs))
	}
	if rs[0].Symbol != "AAPL" || rs[0].Class != market.Stock || rs[0].Exchange != "NASDAQ-GS" {
		t.Errorf("AAPL result = %+v", rs[0])
	}
	if rs[1].Symbol != "AAPX" || rs[1].Class != market.ETF {
		t.Errorf("AAPX result = %+v", rs[1])
	}
}

func TestNewsAbsolutize(t *testing.T) {
	p := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		serveJSON(w, loadFixture(t, "news.json"))
	})

	items, err := p.News(context.Background(), "aapl", 10)
	if err != nil {
		t.Fatalf("News: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("got %d items, want 2", len(items))
	}
	one := items[0]
	if one.ID != "28846991" {
		t.Errorf("id = %q, want 28846991", one.ID)
	}
	if !strings.HasPrefix(one.URL, "http") || !strings.HasSuffix(one.URL, "/articles/one") {
		t.Errorf("URL = %q, want absolutised /articles/one", one.URL)
	}
	if !strings.HasPrefix(one.URL, p.wwwBase+"/") {
		t.Errorf("URL %q not prefixed with www base %q", one.URL, p.wwwBase)
	}
	// crypto related symbol dropped, equities upper-cased.
	if len(one.Symbols) != 2 || one.Symbols[0] != "AAPL" || one.Symbols[1] != "MSFT" {
		t.Errorf("symbols = %v, want [AAPL MSFT]", one.Symbols)
	}
	if one.Published.IsZero() {
		t.Errorf("published time is zero")
	}
	// Already-absolute URLs are left untouched.
	if items[1].URL != "https://www.example.com/absolute" {
		t.Errorf("absolute URL = %q", items[1].URL)
	}
}

func TestFinancialsConversion(t *testing.T) {
	p := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		serveJSON(w, loadFixture(t, "financials.json"))
	})

	f, err := p.Financials(context.Background(), "AAPL", true)
	if err != nil {
		t.Fatalf("Financials: %v", err)
	}
	if f.Frequency != "annual" {
		t.Errorf("frequency = %q, want annual", f.Frequency)
	}
	if len(f.Statements) != 4 {
		t.Fatalf("got %d statements, want 4", len(f.Statements))
	}
	income := f.Statements[0]
	if len(income.Periods) != 2 || income.Periods[0] != "9/26/2026" {
		t.Errorf("periods = %v", income.Periods)
	}
	// "Operating Expenses" (all-empty) must be dropped; two data rows remain.
	if len(income.Rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(income.Rows))
	}
	rev := income.Rows[0]
	if rev.Label != "Total Revenue" {
		t.Errorf("row0 label = %q", rev.Label)
	}
	// "$478,834,000" is in thousands → raw 478,834,000,000.
	if rev.Values[0] == nil || *rev.Values[0] != 478834000000 {
		t.Errorf("revenue[0] = %v, want 478834000000", rev.Values[0])
	}
	if rev.Values[1] == nil || *rev.Values[1] != 416161000000 {
		t.Errorf("revenue[1] = %v, want 416161000000", rev.Values[1])
	}
	// "(1,234)" is negative, "--" is nil.
	other := income.Rows[1]
	if other.Values[0] == nil || *other.Values[0] != -1234000 {
		t.Errorf("other[0] = %v, want -1234000", other.Values[0])
	}
	if other.Values[1] != nil {
		t.Errorf("other[1] = %v, want nil", *other.Values[1])
	}
}

func TestErrNotFoundOnNullData(t *testing.T) {
	p := newTestProvider(t, func(w http.ResponseWriter, r *http.Request) {
		serveJSON(w, loadFixture(t, "null.json"))
	})

	if _, err := p.Chart(context.Background(), "ZZZZZZZ", market.Range1M); !errors.Is(err, market.ErrNotFound) {
		t.Errorf("Chart error = %v, want ErrNotFound", err)
	}
	if _, err := p.Profile(context.Background(), "ZZZZZZZ"); !errors.Is(err, market.ErrNotFound) {
		t.Errorf("Profile error = %v, want ErrNotFound", err)
	}
}
