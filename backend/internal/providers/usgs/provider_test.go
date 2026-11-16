package usgs

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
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

func TestAntimeridianQuery(t *testing.T) {
	bbox := market.CountryBBox["FJ"] // Fiji: MinLon 177.29, MaxLon -179.79
	if !(bbox.MinLon > bbox.MaxLon) {
		t.Fatal("Fiji bbox does not cross the antimeridian; pick another")
	}

	var raw string
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw = r.URL.RawQuery
		_, _ = w.Write(readFixture(t, "chile.json"))
	}))

	if _, err := p.Hazards(context.Background(), market.Country{Code: "FJ", Name: "Fiji"}, bbox); err != nil {
		t.Fatal(err)
	}

	q, err := url.ParseQuery(raw)
	if err != nil {
		t.Fatal(err)
	}
	minLon := mustFloat(t, q.Get("minlongitude"))
	maxLon := mustFloat(t, q.Get("maxlongitude"))
	if minLon != bbox.MinLon {
		t.Errorf("minlongitude = %v, want %v", minLon, bbox.MinLon)
	}
	if diff := maxLon - (bbox.MaxLon + 360); diff < -1e-9 || diff > 1e-9 {
		t.Errorf("maxlongitude = %v, want %v (MaxLon+360)", maxLon, bbox.MaxLon+360)
	}
}

func TestPlaceFilteringChile(t *testing.T) {
	c := market.Country{Code: "CL", Name: "Chile"}
	bbox := market.CountryBBox["CL"]

	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(readFixture(t, "chile.json"))
	}))

	hs, err := p.Hazards(context.Background(), c, bbox)
	if err != nil {
		t.Fatal(err)
	}

	if len(hs) != 2 {
		t.Fatalf("got %d hazards, want 2 Chile events (Argentina/Bolivia dropped): %+v", len(hs), hs)
	}
	for _, h := range hs {
		if !strings.Contains(h.Title, "Chile") {
			t.Errorf("non-Chile event kept: %q", h.Title)
		}
		if strings.Contains(h.Title, "Argentina") || strings.Contains(h.Title, "Bolivia") {
			t.Errorf("neighbour event kept: %q", h.Title)
		}
		if h.Kind != "earthquake" || h.Source != "usgs" {
			t.Errorf("kind/source = %q/%q", h.Kind, h.Source)
		}
		if h.Time.IsZero() || h.URL == "" {
			t.Errorf("incomplete hazard: %+v", h)
		}
	}

	// Title format: "M{magnitude:.1f} — {place}".
	wantTitle := "M4.6 — 100 km WSW of Lebu, Chile"
	if hs[0].Title != wantTitle {
		t.Errorf("title = %q, want %q", hs[0].Title, wantTitle)
	}
	if hs[0].Magnitude != 4.6 {
		t.Errorf("magnitude = %v, want 4.6", hs[0].Magnitude)
	}
}

func TestZeroBBox(t *testing.T) {
	p := New(httpx.New())
	hs, err := p.Hazards(context.Background(), market.Country{Code: "XX", Name: "X"}, market.BBox{})
	if err != nil {
		t.Fatalf("zero bbox must not error: %v", err)
	}
	if len(hs) != 0 {
		t.Errorf("got %d hazards, want 0", len(hs))
	}
}

func TestContainsWord(t *testing.T) {
	cases := []struct {
		haystack, needle string
		want             bool
	}{
		{"100 km WSW of Lebu, Chile", "chile", true},
		{"19 km NW of Albardón, Argentina", "chile", false},
		{"south of the Fiji Islands", "fiji", true},
		{"5 km S of Niamey, Niger", "niger", true},
		{"10 km N of Abuja, Nigeria", "niger", false}, // "niger" must not match "nigeria"
		{"region", "region", true},
	}
	for _, c := range cases {
		if got := containsWord(strings.ToLower(c.haystack), c.needle); got != c.want {
			t.Errorf("containsWord(%q, %q) = %v, want %v", c.haystack, c.needle, got, c.want)
		}
	}
}

func mustFloat(t *testing.T, s string) float64 {
	t.Helper()
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return f
}
