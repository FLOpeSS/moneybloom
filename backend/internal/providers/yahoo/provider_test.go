package yahoo

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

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

// newTestProvider wires a Provider to an httptest server handling the full
// handshake (fc cookie + getcrumb) and data endpoints.
func newTestProvider(t *testing.T, mux *http.ServeMux) *Provider {
	t.Helper()
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	p := New(httpx.New())
	p.fcBase = srv.URL
	p.crumbBase = srv.URL
	p.base = srv.URL
	return p
}

func TestChart(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "A3", Value: "cookievalue", Path: "/"})
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/v1/test/getcrumb", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("crumb123"))
	})
	mux.HandleFunc("/v8/finance/chart/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("range") == "" || r.URL.Query().Get("interval") == "" {
			t.Errorf("missing range/interval: %v", r.URL.Query())
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(readFixture(t, "chart.json"))
	})
	p := newTestProvider(t, mux)

	c, err := p.Chart(context.Background(), "aapl", market.Range1D)
	if err != nil {
		t.Fatalf("Chart: %v", err)
	}
	if c.Interval != "5m" {
		t.Errorf("Interval = %q, want 5m", c.Interval)
	}
	if c.Symbol != "AAPL" {
		t.Errorf("Symbol = %q", c.Symbol)
	}
	if c.PrevClose != 147.81 {
		t.Errorf("PrevClose = %v", c.PrevClose)
	}
	// Middle timestamp had nulls and must be skipped: 2 candles remain.
	if len(c.Candles) != 2 {
		t.Fatalf("want 2 candles (nulls skipped), got %d", len(c.Candles))
	}
	if c.Candles[0].Close != 147.8 || c.Candles[1].Close != 147.6 {
		t.Errorf("unexpected candles %+v", c.Candles)
	}
	if c.Candles[0].Volume != 1000000 {
		t.Errorf("volume = %v", c.Candles[0].Volume)
	}
	if c.Source != "yahoo" {
		t.Errorf("Source = %q", c.Source)
	}
}

func TestChartRangeParams(t *testing.T) {
	got := map[string]bool{}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "A3", Value: "v", Path: "/"})
	})
	mux.HandleFunc("/v1/test/getcrumb", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("crumb123"))
	})
	mux.HandleFunc("/v8/finance/chart/", func(w http.ResponseWriter, r *http.Request) {
		got[r.URL.Query().Get("range")+"|"+r.URL.Query().Get("interval")] = true
		_, _ = w.Write(readFixture(t, "chart.json"))
	})
	p := newTestProvider(t, mux)

	if _, err := p.Chart(context.Background(), "AAPL", market.Range1M); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Chart(context.Background(), "AAPL", market.Range5Y); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Chart(context.Background(), "AAPL", market.RangeMax); err != nil {
		t.Fatal(err)
	}
	if !got["1mo|1d"] || !got["5y|1wk"] || !got["max|1mo"] {
		t.Errorf("missing param mappings: %v", got)
	}
}

func TestChartNotFound(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "A3", Value: "v", Path: "/"})
	})
	mux.HandleFunc("/v1/test/getcrumb", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("crumb123"))
	})
	mux.HandleFunc("/v8/finance/chart/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"chart":{"result":null,"error":null}}`))
	})
	p := newTestProvider(t, mux)

	if _, err := p.Chart(context.Background(), "NOPE", market.Range1D); !errors.Is(err, market.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestQuote(t *testing.T) {
	var gotCrumb string
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "A3", Value: "v", Path: "/"})
	})
	mux.HandleFunc("/v1/test/getcrumb", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("crumb123"))
	})
	mux.HandleFunc("/v7/finance/quote", func(w http.ResponseWriter, r *http.Request) {
		gotCrumb = r.URL.Query().Get("crumb")
		if r.URL.Query().Get("symbols") == "" {
			t.Error("missing symbols")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(readFixture(t, "quote.json"))
	})
	p := newTestProvider(t, mux)

	got, err := p.Quotes(context.Background(), []string{"AAPL", "BTC-USD"})
	if err != nil {
		t.Fatalf("Quotes: %v", err)
	}
	if gotCrumb != "crumb123" {
		t.Errorf("crumb param = %q", gotCrumb)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 quotes, got %d", len(got))
	}
	if got[0].Symbol != "AAPL" || got[0].Class != market.Stock {
		t.Errorf("unexpected quote0 %+v", got[0])
	}
	if got[1].Class != market.Crypto {
		t.Errorf("BTC-USD class = %v", got[1].Class)
	}
	if got[0].MarketState != "regular" {
		t.Errorf("MarketState = %q", got[0].MarketState)
	}
}

func TestSearch(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "A3", Value: "v", Path: "/"})
	})
	mux.HandleFunc("/v1/test/getcrumb", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("crumb123"))
	})
	mux.HandleFunc("/v1/finance/search", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(readFixture(t, "search.json"))
	})
	p := newTestProvider(t, mux)

	got, err := p.Search(context.Background(), "apple", 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 results, got %d", len(got))
	}
	if got[0].Symbol != "AAPL" || got[1].Class != market.ETF {
		t.Errorf("unexpected search results %+v", got)
	}
}

func TestFXSymbolMapping(t *testing.T) {
	if got := fxToYahoo("USD", "BRL"); got != "BRL=X" {
		t.Errorf("fxToYahoo(USD,BRL) = %q, want BRL=X", got)
	}
	if got := fxToYahoo("EUR", "BRL"); got != "EURBRL=X" {
		t.Errorf("fxToYahoo(EUR,BRL) = %q, want EURBRL=X", got)
	}
	if c, ok := yahooFXToCanonical("BRL=X"); !ok || c != "USD-BRL" {
		t.Errorf("yahooFXToCanonical(BRL=X) = %q,%v want USD-BRL,true", c, ok)
	}
	if c, ok := yahooFXToCanonical("EURBRL=X"); !ok || c != "EUR-BRL" {
		t.Errorf("yahooFXToCanonical(EURBRL=X) = %q,%v want EUR-BRL,true", c, ok)
	}
	if _, ok := yahooFXToCanonical("BTC-USD"); ok {
		t.Error("BTC-USD is crypto and must not map to canonical FX")
	}
}

func TestQuotesFX(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "A3", Value: "v", Path: "/"})
	})
	mux.HandleFunc("/v1/test/getcrumb", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("crumb123"))
	})
	mux.HandleFunc("/v7/finance/quote", func(w http.ResponseWriter, r *http.Request) {
		if syms := r.URL.Query().Get("symbols"); syms != "BRL=X" {
			t.Errorf("symbols = %q, want BRL=X", syms)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"quoteResponse":{"result":[{"quoteType":"CURRENCY","currency":"BRL","symbol":"BRL=X","regularMarketPrice":5.66,"regularMarketChange":0.03,"shortName":"USD/BRL"}],"error":null}}`))
	})
	p := newTestProvider(t, mux)

	qs, err := p.Quotes(context.Background(), []string{"USD-BRL"})
	if err != nil {
		t.Fatalf("Quotes: %v", err)
	}
	if len(qs) != 1 {
		t.Fatalf("got %d quotes, want 1", len(qs))
	}
	if qs[0].Symbol != "USD-BRL" || qs[0].Class != market.FX {
		t.Errorf("symbol/class = %s/%s, want USD-BRL/fx", qs[0].Symbol, qs[0].Class)
	}
}

func TestChartFX(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "A3", Value: "v", Path: "/"})
	})
	mux.HandleFunc("/v1/test/getcrumb", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("crumb123"))
	})
	mux.HandleFunc("/v8/finance/chart/", func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.URL.Path, "EURBRL=X") {
			t.Errorf("path %q should use EURBRL=X", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(readFixture(t, "chart.json"))
	})
	p := newTestProvider(t, mux)

	c, err := p.Chart(context.Background(), "EUR-BRL", market.Range1M)
	if err != nil {
		t.Fatalf("Chart: %v", err)
	}
	if c.Symbol != "EUR-BRL" {
		t.Errorf("Symbol = %q, want EUR-BRL", c.Symbol)
	}
}

func TestSearchFX(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "A3", Value: "v", Path: "/"})
	})
	mux.HandleFunc("/v1/test/getcrumb", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("crumb123"))
	})
	mux.HandleFunc("/v1/finance/search", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"quotes":[{"exchange":"CCY","shortname":"USD/BRL","quoteType":"CURRENCY","symbol":"BRL=X"},{"exchange":"NMS","shortname":"Apple Inc.","quoteType":"EQUITY","symbol":"AAPL"}]}`))
	})
	p := newTestProvider(t, mux)

	rs, err := p.Search(context.Background(), "brl", 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(rs) != 2 {
		t.Fatalf("got %d results, want 2", len(rs))
	}
	if rs[0].Symbol != "USD-BRL" || rs[0].Class != market.FX {
		t.Errorf("currency result = %+v", rs[0])
	}
	if rs[1].Symbol != "AAPL" || rs[1].Class != market.Stock {
		t.Errorf("equity result = %+v", rs[1])
	}
}

func TestHandshake429(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	})
	p := newTestProvider(t, mux)

	_, err := p.Chart(context.Background(), "AAPL", market.Range1D)
	if !errors.Is(err, market.ErrRateLimited) {
		t.Errorf("err = %v, want ErrRateLimited", err)
	}
}

func Test401RefreshesOnce(t *testing.T) {
	var crumbCalls int32
	var chartCalls int32
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "A3", Value: "v", Path: "/"})
	})
	mux.HandleFunc("/v1/test/getcrumb", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&crumbCalls, 1)
		_, _ = w.Write([]byte("crumb123"))
	})
	mux.HandleFunc("/v8/finance/chart/", func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&chartCalls, 1) == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"finance":{"result":null,"error":{"code":"unauthorized","description":"Invalid Crumb"}}}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(readFixture(t, "chart.json"))
	})
	p := newTestProvider(t, mux)

	c, err := p.Chart(context.Background(), "AAPL", market.Range1D)
	if err != nil {
		t.Fatalf("Chart: %v", err)
	}
	if len(c.Candles) != 2 {
		t.Errorf("want 2 candles, got %d", len(c.Candles))
	}
	if crumbCalls != 2 {
		t.Errorf("crumb fetched %d times, want 2 (refreshed once)", crumbCalls)
	}
	if chartCalls != 2 {
		t.Errorf("chart called %d times, want 2", chartCalls)
	}
}
