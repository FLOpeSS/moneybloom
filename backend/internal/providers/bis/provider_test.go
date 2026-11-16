package bis

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

func newTestProvider(t *testing.T, handler http.Handler) *Provider {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	p := New(httpx.New())
	p.base = srv.URL + "/M"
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

func TestPolicyRate(t *testing.T) {
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/csv")
		_, _ = w.Write(readFixture(t, "br.csv"))
	}))

	ind, err := p.PolicyRate(context.Background(), "BR")
	if err != nil {
		t.Fatal(err)
	}
	if ind.ID != market.IndPolicyRate {
		t.Errorf("ID = %q", ind.ID)
	}
	if ind.Source != "bis" {
		t.Errorf("source = %q", ind.Source)
	}
	// 4 valid rows; the empty-OBS_VALUE row (2099-12) is skipped.
	if len(ind.Points) != 4 {
		t.Fatalf("got %d points, want 4", len(ind.Points))
	}
	if ind.Points[0].Date != "2026-07" || ind.Points[0].Value != 14.25 {
		t.Errorf("first = %+v", ind.Points[0])
	}
	if ind.Points[3].Date != "2026-10" || ind.Points[3].Value != 13.75 {
		t.Errorf("last = %+v", ind.Points[3])
	}
	// ascending order.
	for i := 1; i < len(ind.Points); i++ {
		if ind.Points[i].Date <= ind.Points[i-1].Date {
			t.Fatalf("not ascending: %v", ind.Points)
		}
	}
}

func TestPolicyRates(t *testing.T) {
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/csv")
		_, _ = w.Write(readFixture(t, "all.csv"))
	}))

	m, err := p.PolicyRates(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// 4 rows in fixture: US, BR, XM, HR — HR is NaN and must be skipped.
	if len(m) != 3 {
		t.Fatalf("got %d entries, want 3 (NaN skipped)", len(m))
	}
	if _, ok := m["HR"]; ok {
		t.Error("HR (NaN) should be skipped")
	}
	if v, ok := m["US"]; !ok || v.Date != "2026-10" || v.Value != 3.875 {
		t.Errorf("US = %+v", m["US"])
	}
	if v, ok := m["XM"]; !ok || v.Value != 2.5 {
		t.Errorf("XM = %+v", m["XM"])
	}
}

func TestPolicyRateNotFound(t *testing.T) {
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))

	_, err := p.PolicyRate(context.Background(), "ZZ")
	if !errors.Is(err, market.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}
