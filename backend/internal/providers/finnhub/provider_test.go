package finnhub

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"moneybloom/internal/httpx"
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
	p := New(httpx.New(), "test-key")
	p.base = srv.URL
	return p
}

func TestQuotesSkipsUnknownAndUSD(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/quote", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Query().Get("symbol") {
		case "AAPL":
			_, _ = w.Write(readFixture(t, "quote.json"))
		case "ZZZZ":
			_, _ = w.Write(readFixture(t, "quote_unknown.json"))
		default:
			_, _ = w.Write(readFixture(t, "quote_unknown.json"))
		}
	})
	p := newTestProvider(t, mux)

	got, err := p.Quotes(context.Background(), []string{"AAPL", "ZZZZ", "BTC-USD"})
	if err != nil {
		t.Fatalf("Quotes: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 quote (unknown omitted, -USD skipped), got %d", len(got))
	}
	if got[0].Symbol != "AAPL" || got[0].Price != 261.74 {
		t.Errorf("unexpected quote %+v", got[0])
	}
	if got[0].ChangePct != 0.0153 {
		t.Errorf("ChangePct = %v, want 0.0153", got[0].ChangePct)
	}
}

func TestNewsSymbol(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/company-news", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("symbol") != "AAPL" {
			t.Errorf("symbol param = %q", r.URL.Query().Get("symbol"))
		}
		if r.URL.Query().Get("from") == "" || r.URL.Query().Get("to") == "" {
			t.Errorf("missing from/to: %v", r.URL.Query())
		}
		_, _ = w.Write(readFixture(t, "company_news.json"))
	})
	p := newTestProvider(t, mux)

	got, err := p.News(context.Background(), "AAPL", 0)
	if err != nil {
		t.Fatalf("News: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 items, got %d", len(got))
	}
	if got[0].Publisher != "Reuters" {
		t.Errorf("Publisher = %q", got[0].Publisher)
	}
	if len(got[1].Symbols) != 2 || got[1].Symbols[0] != "AAPL" {
		t.Errorf("Symbols = %v", got[1].Symbols)
	}
}

func TestNewsGeneral(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/news", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("category") != "general" {
			t.Errorf("category = %q", r.URL.Query().Get("category"))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(readFixture(t, "general_news.json"))
	})
	p := newTestProvider(t, mux)

	got, err := p.News(context.Background(), "", 0)
	if err != nil {
		t.Fatalf("News: %v", err)
	}
	if len(got) != 1 || got[0].Title == "" {
		t.Fatalf("unexpected general news: %+v", got)
	}
}

func TestProfile(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/stock/profile2", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(readFixture(t, "profile2.json"))
	})
	p := newTestProvider(t, mux)

	pr, err := p.Profile(context.Background(), "AAPL")
	if err != nil {
		t.Fatalf("Profile: %v", err)
	}
	if pr.Name != "Apple Inc" || pr.Industry != "Technology" {
		t.Errorf("unexpected profile %+v", pr)
	}
	if len(pr.KeyStats) != 1 || pr.KeyStats[0].Label != "Market Cap" {
		t.Errorf("KeyStats = %+v", pr.KeyStats)
	}
}

func TestSearch(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/search", func(w http.ResponseWriter, r *http.Request) {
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
	if got[0].Symbol != "AAPL" {
		t.Errorf("Symbol = %q", got[0].Symbol)
	}
}

func TestEarnings(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/calendar/earnings", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(readFixture(t, "earnings.json"))
	})
	p := newTestProvider(t, mux)

	got, err := p.Earnings(context.Background(), "2026-02-25")
	if err != nil {
		t.Fatalf("Earnings: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 events, got %d", len(got))
	}
	if got[0].Time != "pre" || got[1].Time != "post" {
		t.Errorf("hour mapping wrong: %s, %s", got[0].Time, got[1].Time)
	}
	if got[0].EPSForecast == nil || *got[0].EPSForecast != 2.3 {
		t.Errorf("EPSForecast = %v", got[0].EPSForecast)
	}
}

func TestAuthError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/quote", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"error":"Invalid API key"}`))
	})
	p := newTestProvider(t, mux)

	_, err := p.Quotes(context.Background(), []string{"AAPL"})
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "key") {
		t.Errorf("expected key hint in error, got %v", err)
	}
}
