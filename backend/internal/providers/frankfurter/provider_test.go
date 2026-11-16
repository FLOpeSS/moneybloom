package frankfurter

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"moneybloom/internal/httpx"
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
