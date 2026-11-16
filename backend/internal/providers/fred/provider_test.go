package fred

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

func newTestProvider(t *testing.T, handler http.Handler) *Provider {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	p := New(httpx.New(), "")
	p.csvBase = srv.URL
	p.apiBase = srv.URL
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

func from() time.Time { return time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC) }

func TestSeriesCSV(t *testing.T) {
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/csv")
		_, _ = w.Write(readFixture(t, "dgs10.csv"))
	}))

	s, err := p.Series(context.Background(), "DGS10", from())
	if err != nil {
		t.Fatal(err)
	}
	if s.ID != "DGS10" {
		t.Errorf("ID = %q, want DGS10", s.ID)
	}
	if s.Title != "10-Year Treasury Yield" || s.Units != "%" {
		t.Errorf("title/units = %q/%q", s.Title, s.Units)
	}
	// "" and "." rows are skipped: 3 valid points.
	if len(s.Points) != 3 {
		t.Fatalf("got %d points, want 3", len(s.Points))
	}
	if s.Points[0].Date != "2024-01-02" || s.Points[0].Value != 3.95 {
		t.Errorf("first point = %+v", s.Points[0])
	}
	if s.Points[2].Date != "2024-01-09" || s.Points[2].Value != 4.02 {
		t.Errorf("last point = %+v", s.Points[2])
	}
	if s.Source != "fred" {
		t.Errorf("source = %q", s.Source)
	}
}

func TestSeriesJSON(t *testing.T) {
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(readFixture(t, "observations.json"))
	}))
	p.apiKey = "abcdefghijklmnopqrstuvwxyz123456"

	s, err := p.Series(context.Background(), "DGS10", from())
	if err != nil {
		t.Fatal(err)
	}
	// "." and "" skipped: 2 valid points.
	if len(s.Points) != 2 {
		t.Fatalf("got %d points, want 2", len(s.Points))
	}
	if s.Points[0].Date != "2024-01-02" || s.Points[1].Date != "2024-01-05" {
		t.Errorf("points = %+v", s.Points)
	}
}

func TestSeriesUnknownHTML(t *testing.T) {
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<!DOCTYPE html><html><head><title>Error</title></head><body>not found</body></html>"))
	}))

	_, err := p.Series(context.Background(), "NOPE", from())
	if !errors.Is(err, market.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestSeriesJSONError(t *testing.T) {
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"error_code":400,"error_message":"Bad Request. The series does not exist."}`))
	}))
	p.apiKey = "abcdefghijklmnopqrstuvwxyz123456"

	_, err := p.Series(context.Background(), "NOPE", from())
	if !errors.Is(err, market.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestSeriesUnknownTitle(t *testing.T) {
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/csv")
		_, _ = w.Write([]byte("observation_date,CUSTOM\n2024-01-02,1.5\n"))
	}))

	s, err := p.Series(context.Background(), "CUSTOM", from())
	if err != nil {
		t.Fatal(err)
	}
	if s.Title != "CUSTOM" || s.Units != "" {
		t.Errorf("title/units = %q/%q, want CUSTOM/''", s.Title, s.Units)
	}
}

func TestKnownSeries(t *testing.T) {
	ks := KnownSeries()
	if len(ks) != len(known) {
		t.Fatalf("got %d series, want %d", len(ks), len(known))
	}
	for i := 1; i < len(ks); i++ {
		if ks[i-1].ID >= ks[i].ID {
			t.Fatalf("not sorted: %q >= %q", ks[i-1].ID, ks[i].ID)
		}
	}
	found := false
	for _, k := range ks {
		if k.Points != nil {
			t.Errorf("KnownSeries %q should have no points", k.ID)
		}
		if k.ID == "DGS10" {
			found = true
			if k.Title != "10-Year Treasury Yield" || k.Units != "%" {
				t.Errorf("DGS10 title/units = %q/%q", k.Title, k.Units)
			}
		}
	}
	if !found {
		t.Error("DGS10 missing from KnownSeries")
	}
}
