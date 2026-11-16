package eonet

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return b
}

func TestEvents(t *testing.T) {
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(readFixture(t, "events.json"))
	}))

	evs, err := p.Events(context.Background(), time.Now())
	if err != nil {
		t.Fatal(err)
	}

	// 7 fixture events, 1 earthquake skipped.
	if len(evs) != 6 {
		t.Fatalf("got %d events, want 6 (earthquake skipped)", len(evs))
	}

	byID := map[string]market.GeoEvent{}
	for _, e := range evs {
		if e.Kind == "earthquake" {
			t.Error("earthquake must be skipped")
		}
		byID[e.ID] = e
	}

	cyc := byID["eonet:EONET_1"]
	if cyc.Kind != "cyclone" || cyc.Severity != "high" {
		t.Errorf("EONET_1 = %q/%q, want cyclone/high", cyc.Kind, cyc.Severity)
	}
	if cyc.Country != "FJ" {
		t.Errorf("EONET_1 country = %q, want FJ (antimeridian)", cyc.Country)
	}

	wf := byID["eonet:EONET_2"]
	if wf.Kind != "wildfire" || wf.Severity != "medium" || wf.Country != "AU" {
		t.Errorf("EONET_2 = %q/%q/%q, want wildfire/medium/AU", wf.Kind, wf.Severity, wf.Country)
	}

	vol := byID["eonet:EONET_3"]
	if vol.Kind != "volcano" || vol.Severity != "medium" || vol.Country != "IT" {
		t.Errorf("EONET_3 = %q/%q/%q, want volcano/medium/IT", vol.Kind, vol.Severity, vol.Country)
	}
	// Polygon centroid: mean of [10,41],[14,41],[14,44],[10,44].
	if vol.Lat != 42.5 || vol.Lon != 12.0 {
		t.Errorf("EONET_3 centroid = %v,%v, want 12,42.5", vol.Lon, vol.Lat)
	}

	fl := byID["eonet:EONET_4"]
	if fl.Kind != "flood" || fl.Severity != "low" || fl.Country != "" {
		t.Errorf("EONET_4 = %q/%q/%q, want flood/low/empty (ocean)", fl.Kind, fl.Severity, fl.Country)
	}
	if fl.URL != "https://eonet.gsfc.nasa.gov/api/v3/events/EONET_4" {
		t.Errorf("EONET_4 URL = %q, want event link (no source)", fl.URL)
	}

	dr := byID["eonet:EONET_5"]
	if dr.Kind != "drought" || dr.Severity != "low" || dr.Country != "IN" {
		t.Errorf("EONET_5 = %q/%q/%q, want drought/low/IN", dr.Kind, dr.Severity, dr.Country)
	}

	ice := byID["eonet:EONET_7"]
	if ice.Kind != "other" || ice.Severity != "low" {
		t.Errorf("EONET_7 = %q/%q, want other/low", ice.Kind, ice.Severity)
	}

	for _, e := range evs {
		if e.Source != "eonet" {
			t.Errorf("source = %q", e.Source)
		}
		if e.Time.IsZero() {
			t.Errorf("time not parsed: %+v", e)
		}
	}
}

func TestEonetKind(t *testing.T) {
	cases := map[string]string{
		"severeStorms": "cyclone",
		"wildfires":    "wildfire",
		"volcanoes":    "volcano",
		"floods":       "flood",
		"drought":      "drought",
		"seaLakeIce":   "other",
		"icebergs":     "other",
	}
	for in, want := range cases {
		got, ok := eonetKind(eonetEvent{Categories: []eonetCategory{{ID: in}}})
		if !ok || got != want {
			t.Errorf("eonetKind(%q) = %q,%v, want %q,true", in, got, ok, want)
		}
	}
	if _, ok := eonetKind(eonetEvent{Categories: []eonetCategory{{ID: "earthquakes"}}}); ok {
		t.Error("earthquakes must be skipped")
	}
}

func TestCountryAt(t *testing.T) {
	cases := []struct {
		lon, lat float64
		want     string
	}{
		{178.0, -17.5, "FJ"}, // antimeridian box (MinLon > MaxLon)
		{134.0, -24.0, "AU"},
		{12.0, 42.5, "IT"},
		{-30.0, -30.0, ""}, // South Atlantic
	}
	for _, c := range cases {
		if got := countryAt(c.lon, c.lat); got != c.want {
			t.Errorf("countryAt(%v,%v) = %q, want %q", c.lon, c.lat, got, c.want)
		}
	}
}

func TestPolygonCentroid(t *testing.T) {
	// Closed ring; the closing duplicate must be dropped before averaging.
	c := []any{
		[]any{[]any{10.0, 41.0}, []any{14.0, 41.0}, []any{14.0, 44.0}, []any{10.0, 44.0}, []any{10.0, 41.0}},
	}
	lon, lat := polygonCentroid(c)
	if lon != 12.0 || lat != 42.5 {
		t.Errorf("polygonCentroid = %v,%v, want 12,42.5", lon, lat)
	}
}
