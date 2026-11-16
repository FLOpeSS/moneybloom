package gdacs

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return b
}

func TestEventKind(t *testing.T) {
	cases := map[string]string{
		"EQ": "earthquake",
		"TC": "cyclone",
		"FL": "flood",
		"VO": "volcano",
		"DR": "drought",
		"WF": "wildfire",
		"TS": "tsunami",
		"XX": "other",
	}
	for in, want := range cases {
		if got := eventKind(in); got != want {
			t.Errorf("eventKind(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestHazardsMapping(t *testing.T) {
	var requested string
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested = r.URL.RawQuery
		_, _ = w.Write(readFixture(t, "events.json"))
	}))

	hs, err := p.Hazards(context.Background(), market.Country{ISO3: "BRA"}, market.BBox{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(requested, "country=BRA") || !strings.Contains(requested, "fromdate=") || !strings.Contains(requested, "todate=") {
		t.Errorf("query params wrong: %q", requested)
	}

	// Fixture: DR (drought, Orange), EQ (earthquake, skipped), DR, TC (cyclone, Red).
	if len(hs) != 3 {
		t.Fatalf("got %d hazards, want 3 (EQ skipped)", len(hs))
	}
	var kinds []string
	for _, h := range hs {
		if h.Kind == "earthquake" {
			t.Error("GDACS earthquake must be skipped")
		}
		if h.Source != "gdacs" {
			t.Errorf("source = %q", h.Source)
		}
		if h.Time.IsZero() {
			t.Errorf("time not parsed: %+v", h)
		}
		if h.URL == "" {
			t.Errorf("missing URL: %+v", h)
		}
		if h.Lat == 0 && h.Lon == 0 {
			t.Errorf("missing coordinates: %+v", h)
		}
		kinds = append(kinds, h.Kind)
	}
	// Two droughts, one cyclone.
	dr, tc := 0, 0
	for _, k := range kinds {
		switch k {
		case "drought":
			dr++
		case "cyclone":
			tc++
		}
	}
	if dr != 2 || tc != 1 {
		t.Errorf("kinds = %v, want 2 drought + 1 cyclone", kinds)
	}

	// Alert must be lower-cased.
	for _, h := range hs {
		if h.Alert != "" && h.Alert != strings.ToLower(h.Alert) {
			t.Errorf("alert not lower-cased: %q", h.Alert)
		}
	}
}

func TestHazardsEmptyBody(t *testing.T) {
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	hs, err := p.Hazards(context.Background(), market.Country{ISO3: "PHL"}, market.BBox{})
	if err != nil {
		t.Fatalf("empty GDACS response must not error: %v", err)
	}
	if len(hs) != 0 {
		t.Errorf("got %d hazards, want 0", len(hs))
	}
}

func TestHazardsEmptyISO3(t *testing.T) {
	p := New(httpx.New())
	hs, err := p.Hazards(context.Background(), market.Country{}, market.BBox{})
	if err != nil {
		t.Fatalf("empty ISO3 must not error: %v", err)
	}
	if len(hs) != 0 {
		t.Errorf("got %d hazards, want 0", len(hs))
	}
}

func TestWithKind(t *testing.T) {
	for _, c := range []struct{ kind, in, want string }{
		{"drought", "Europe-2026", "Drought · Europe-2026"},
		{"flood", "Flood in Brazil", "Flood in Brazil"},
		{"cyclone", "Typhoon FUNG-WONG", "Typhoon FUNG-WONG"},
		{"cyclone", "MELISSA-25", "Tropical cyclone · MELISSA-25"},
		{"other", "Something", "Something"},
	} {
		if got := withKind(c.kind, c.in); got != c.want {
			t.Errorf("withKind(%q,%q) = %q, want %q", c.kind, c.in, got, c.want)
		}
	}
}
