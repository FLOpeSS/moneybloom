package owid

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"strings"
	"testing"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

func newTestProvider(t *testing.T) *Provider {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		slug := strings.TrimSuffix(path.Base(r.URL.Path), ".csv")
		b, err := os.ReadFile("testdata/" + slug + ".csv")
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/csv")
		_, _ = w.Write(b)
	}))
	t.Cleanup(srv.Close)
	p := New(httpx.New())
	p.base = srv.URL
	return p
}

func TestParseCSV(t *testing.T) {
	b, err := os.ReadFile("testdata/electoral-democracy-index.csv")
	if err != nil {
		t.Fatal(err)
	}
	by, err := parseCSV(b, indicatorSpecs[market.IndDemocracy])
	if err != nil {
		t.Fatal(err)
	}

	// ISO3 "BRA" mapped to ISO2 "BR"; year 1789 filtered out (pre-1950).
	pts := by["BR"]
	if len(pts) != 3 {
		t.Fatalf("BR points = %d, want 3 (1789 dropped)", len(pts))
	}
	want := []market.MacroPoint{
		{Date: "2023", Value: 0.79},
		{Date: "2024", Value: 0.799},
		{Date: "2025", Value: 0.784},
	}
	for i := range want {
		if pts[i] != want[i] {
			t.Errorf("BR[%d] = %+v, want %+v", i, pts[i], want[i])
		}
	}

	// Aggregates (OWID_ prefix, empty code) are absent.
	for _, code := range []string{"OWID_WRL", ""} {
		if _, ok := by[code]; ok {
			t.Errorf("aggregate code %q should have been skipped", code)
		}
	}
	if _, ok := by["World"]; ok {
		t.Error("non-ISO2 aggregate entity should not appear")
	}
}

func TestRegimeValue(t *testing.T) {
	cases := map[string]float64{
		"Closed autocracy":    0,
		"Electoral autocracy": 1,
		"Electoral democracy": 2,
		"Liberal democracy":   3,
	}
	for in, want := range cases {
		if got, ok := regimeValue(in); !ok || got != want {
			t.Errorf("regimeValue(%q) = %v,%v, want %v,true", in, got, ok, want)
		}
	}
	if _, ok := regimeValue("Not a regime"); ok {
		t.Error("regimeValue should reject unknown labels")
	}
}

func TestParseCSVRegime(t *testing.T) {
	b, err := os.ReadFile("testdata/political-regime.csv")
	if err != nil {
		t.Fatal(err)
	}
	by, err := parseCSV(b, indicatorSpecs[market.IndRegime])
	if err != nil {
		t.Fatal(err)
	}
	pts := by["BR"]
	if len(pts) != 3 {
		t.Fatalf("BR regime points = %d, want 3", len(pts))
	}
	for _, p := range pts {
		if p.Value != 2 {
			t.Errorf("BR regime value = %v, want 2 (Electoral democracy)", p.Value)
		}
	}
	if last := pts[len(pts)-1]; last.Date != "2025" {
		t.Errorf("last regime date = %q, want 2025", last.Date)
	}
}

func TestCountryIndicators(t *testing.T) {
	p := newTestProvider(t)
	inds, err := p.CountryIndicators(context.Background(), "br")
	if err != nil {
		t.Fatal(err)
	}
	if len(inds) != 5 {
		t.Fatalf("got %d indicators, want 5", len(inds))
	}
	byID := map[string]market.Indicator{}
	for _, ind := range inds {
		byID[ind.ID] = ind
		if ind.Source != "owid" {
			t.Errorf("%s source = %q", ind.ID, ind.Source)
		}
		if len(ind.Points) == 0 {
			t.Errorf("%s has no points", ind.ID)
		}
	}
	for _, id := range []string{
		market.IndDemocracy, market.IndPressFreedom, market.IndCorruption,
		market.IndHDI, market.IndRegime,
	} {
		if _, ok := byID[id]; !ok {
			t.Errorf("missing indicator %s", id)
		}
	}

	// A country with no rows still loads (no error, empty result).
	empty, err := p.CountryIndicators(context.Background(), "JP")
	if err != nil {
		t.Fatal(err)
	}
	if len(empty) != 0 {
		t.Errorf("JP should have no series, got %d", len(empty))
	}
}

func TestLatest(t *testing.T) {
	p := newTestProvider(t)
	latest, err := p.Latest(context.Background(), market.IndDemocracy)
	if err != nil {
		t.Fatal(err)
	}
	v, ok := latest["BR"]
	if !ok {
		t.Fatal("no latest for BR")
	}
	if v.Value != 0.784 || v.Date != "2025" {
		t.Errorf("BR democracy latest = %+v, want {0.784 2025}", v)
	}

	// Regime latest is the numeric ordinal.
	regime, err := p.Latest(context.Background(), market.IndRegime)
	if err != nil {
		t.Fatal(err)
	}
	if rv, ok := regime["BR"]; !ok || rv.Value != 2 {
		t.Errorf("BR regime latest = %+v, want value 2", rv)
	}
}

func TestLatestUnknown(t *testing.T) {
	p := newTestProvider(t)
	_, err := p.Latest(context.Background(), "gdp")
	if !errors.Is(err, market.ErrUnsupported) {
		t.Errorf("err = %v, want ErrUnsupported", err)
	}
}
