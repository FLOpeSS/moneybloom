package usgs

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

func newFeedTestProvider(t *testing.T, handler http.Handler) *Provider {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	p := New(httpx.New())
	p.feedBase = srv.URL
	return p
}

func TestEvents(t *testing.T) {
	since := time.UnixMilli(1793400000000).UTC()
	p := newFeedTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(readFixture(t, "feed.json"))
	}))

	evs, err := p.Events(context.Background(), since)
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 3 {
		t.Fatalf("got %d events, want 3 (one older than since dropped): %+v", len(evs), evs)
	}

	byID := map[string]market.GeoEvent{}
	for _, e := range evs {
		byID[e.ID] = e
	}

	ca := byID["usgs:us7000abcd"]
	if ca.Country != "US" {
		t.Errorf("CA event country = %q, want US", ca.Country)
	}
	if ca.Severity != "high" {
		t.Errorf("M7.0 severity = %q, want high", ca.Severity)
	}
	if ca.Title != "M7.0 — 32 km W of Ferndale, CA" {
		t.Errorf("title = %q", ca.Title)
	}

	cl := byID["usgs:us7000abcd2"]
	if cl.Country != "CL" {
		t.Errorf("Chile event country = %q, want CL", cl.Country)
	}
	if cl.Severity != "medium" {
		t.Errorf("M5.8 severity = %q, want medium", cl.Severity)
	}

	fj := byID["usgs:us7000abcd3"]
	if fj.Country != "" {
		t.Errorf("offshore event country = %q, want empty", fj.Country)
	}
	if fj.Severity != "low" {
		t.Errorf("M4.6 severity = %q, want low", fj.Severity)
	}

	for _, e := range evs {
		if e.Kind != "earthquake" || e.Source != "usgs" {
			t.Errorf("kind/source = %q/%q", e.Kind, e.Source)
		}
		if !strings.HasPrefix(e.ID, "usgs:") {
			t.Errorf("id = %q, want usgs: prefix", e.ID)
		}
		if e.Time.IsZero() || e.URL == "" {
			t.Errorf("incomplete event: %+v", e)
		}
	}
}

func TestCountryForPlace(t *testing.T) {
	cases := map[string]string{
		"32 km W of Ferndale, CA":           "US",
		"5 km E of the Geysers, California": "US",
		"100 km WSW of Lebu, Chile":         "CL",
		"12 km NNE of Santorini, Greece":    "GR",
		"19 km NW of Albardón, Argentina":   "AR",
		"south of the Fiji Islands":         "",
	}
	for in, want := range cases {
		if got := countryForPlace(in); got != want {
			t.Errorf("countryForPlace(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMagSeverity(t *testing.T) {
	cases := map[float64]string{
		7.0: "high",
		6.5: "high",
		5.8: "medium",
		5.5: "medium",
		4.5: "low",
	}
	for mag, want := range cases {
		if got := magSeverity(mag); got != want {
			t.Errorf("magSeverity(%v) = %q, want %q", mag, got, want)
		}
	}
}
