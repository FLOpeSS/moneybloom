package treasury

import (
	"context"
	"fmt"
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

func TestYieldCurve(t *testing.T) {
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/csv")
		_, _ = w.Write(readFixture(t, "curve.csv"))
	}))

	c, err := p.YieldCurve(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if c.Date != "2026-11-13" {
		t.Errorf("date = %q, want 2026-11-13", c.Date)
	}
	if c.Source != "treasury" {
		t.Errorf("source = %q", c.Source)
	}

	byTenor := map[string]market.CurvePoint{}
	for _, pt := range c.Points {
		byTenor[pt.Tenor] = pt
	}
	if p1, ok := byTenor["1M"]; !ok || p1.Months != 1 || p1.Yield != 4.10 {
		t.Errorf("1M = %+v, want months=1 yield=4.10", p1)
	}
	if p10, ok := byTenor["10Y"]; !ok || p10.Months != 120 || p10.Yield != 5.15 {
		t.Errorf("10Y = %+v, want months=120 yield=5.15", p10)
	}
	if p30, ok := byTenor["30Y"]; !ok || p30.Months != 360 || p30.Yield != 5.47 {
		t.Errorf("30Y = %+v, want months=360 yield=5.47", p30)
	}
	// "4 Mo" was an empty cell in the first data row and must be skipped.
	if _, ok := byTenor["4M"]; ok {
		t.Error("4M should be skipped (empty cell)")
	}
	// "1.5 Month" is fractional and must be skipped.
	if _, ok := byTenor["1.5M"]; ok {
		t.Error("1.5M should be skipped")
	}
	// 13 mapped tenors minus 4M = 12 points.
	if len(c.Points) != 12 {
		t.Fatalf("got %d points, want 12", len(c.Points))
	}
	if c.Points[0].Tenor != "1M" || c.Points[len(c.Points)-1].Tenor != "30Y" {
		t.Errorf("points not ordered short->long: first=%s last=%s", c.Points[0].Tenor, c.Points[len(c.Points)-1].Tenor)
	}
}

func TestYieldCurveFallback(t *testing.T) {
	cur := time.Now().Year()
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/csv")
		if strings.Contains(r.URL.Path, fmt.Sprintf("/%d/", cur)) {
			// empty current-year file: header only
			_, _ = w.Write([]byte("Date,\"1 Mo\",\"3 Mo\"\n"))
			return
		}
		_, _ = w.Write(readFixture(t, "curve.csv"))
	}))

	c, err := p.YieldCurve(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if c.Date != "2026-11-13" || len(c.Points) == 0 {
		t.Errorf("fallback failed: date=%q points=%d", c.Date, len(c.Points))
	}
}

func TestParseCurveSkipsMalformed(t *testing.T) {
	c, err := parseCurve([]byte("Date,\"1 Mo\",\"3 Mo\"\n11/13/2026,4.10,notanumber\n"), "x")
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Points) != 1 || c.Points[0].Tenor != "1M" {
		t.Errorf("got %+v, want only 1M", c.Points)
	}
}

func TestISODate(t *testing.T) {
	if got := isoDate("11/13/2026"); got != "2026-11-13" {
		t.Errorf("isoDate = %q, want 2026-11-13", got)
	}
	if got := isoDate("1/5/2026"); got != "2026-01-05" {
		t.Errorf("isoDate = %q, want 2026-01-05", got)
	}
}
