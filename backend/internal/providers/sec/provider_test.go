package sec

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
	p := New(httpx.New(), "MoneyBloom test@example.com")
	p.base = srv.URL
	p.dataBase = srv.URL
	return p
}

func TestNormTicker(t *testing.T) {
	cases := map[string]string{
		"brk.b":  "BRK-B",
		"BRK-B":  "BRK-B",
		"aapl":   "AAPL",
		" aapl ": "AAPL",
	}
	for in, want := range cases {
		if got := normTicker(in); got != want {
			t.Errorf("normTicker(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFilingURL(t *testing.T) {
	got := filingURL("https://www.sec.gov", 51143, "0000051143-26-000012", "ibm-20251231.htm")
	want := "https://www.sec.gov/Archives/edgar/data/51143/000005114326000012/ibm-20251231.htm"
	if got != want {
		t.Errorf("filingURL = %q, want %q", got, want)
	}
}

func TestFilings(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/files/company_tickers.json", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(readFixture(t, "company_tickers.json"))
	})
	mux.HandleFunc("/submissions/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(readFixture(t, "submissions.json"))
	})
	p := newTestProvider(t, mux)

	got, err := p.Filings(context.Background(), "brk.b", 0)
	if err != nil {
		t.Fatalf("Filings: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("want 3 filings, got %d", len(got))
	}
	// Newest first.
	if got[0].Form != "10-K" || got[1].Form != "8-K" {
		t.Errorf("unexpected order: %s, %s", got[0].Form, got[1].Form)
	}
	if got[0].URL == "" {
		t.Error("expected non-empty URL")
	}
	if !strings.Contains(got[0].URL, "/Archives/edgar/data/1067983/") {
		t.Errorf("unexpected URL %q", got[0].URL)
	}
}

func TestFilingsLimit(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/files/company_tickers.json", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(readFixture(t, "company_tickers.json"))
	})
	mux.HandleFunc("/submissions/", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(readFixture(t, "submissions.json"))
	})
	p := newTestProvider(t, mux)

	got, err := p.Filings(context.Background(), "IBM", 2)
	if err != nil {
		t.Fatalf("Filings: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 filings, got %d", len(got))
	}
}

func TestFilingsUnknownTicker(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/files/company_tickers.json", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(readFixture(t, "company_tickers.json"))
	})
	p := newTestProvider(t, mux)

	_, err := p.Filings(context.Background(), "ZZZZ", 0)
	if !errors.Is(err, market.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}
