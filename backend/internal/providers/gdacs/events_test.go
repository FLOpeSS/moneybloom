package gdacs

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestEventsMapping(t *testing.T) {
	var requested string
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requested = r.URL.RawQuery
		_, _ = w.Write(readFixture(t, "events.json"))
	}))

	since := time.Now().UTC().AddDate(0, 0, -30)
	evs, err := p.Events(context.Background(), since)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(requested, "country=") {
		t.Errorf("Events must not filter by country: %q", requested)
	}
	if !strings.Contains(requested, "fromdate=") || !strings.Contains(requested, "todate=") {
		t.Errorf("query params wrong: %q", requested)
	}

	// Fixture: DR (drought, Orange), EQ (skipped), DR, TC (cyclone, Red).
	if len(evs) != 3 {
		t.Fatalf("got %d events, want 3 (EQ skipped)", len(evs))
	}

	byID := map[string]struct {
		country, severity, kind string
	}{}
	for _, e := range evs {
		if e.Kind == "earthquake" {
			t.Error("GDACS earthquake must be skipped")
		}
		if e.Source != "gdacs" {
			t.Errorf("source = %q", e.Source)
		}
		if e.Time.IsZero() || e.URL == "" {
			t.Errorf("incomplete event: %+v", e)
		}
		if e.Lat == 0 && e.Lon == 0 {
			t.Errorf("missing coordinates: %+v", e)
		}
		if !strings.HasPrefix(e.ID, "gdacs:") {
			t.Errorf("id = %q, want gdacs: prefix", e.ID)
		}
		byID[e.ID] = struct{ country, severity, kind string }{e.Country, e.Severity, e.Kind}
	}

	if got := byID["gdacs:DR1023877"]; got.country != "AW" || got.kind != "drought" || got.severity != "medium" {
		t.Errorf("DR1023877 = %+v, want AW/drought/medium", got)
	}
	if got := byID["gdacs:DR1027449"]; got.country != "BZ" || got.kind != "drought" {
		t.Errorf("DR1027449 = %+v, want BZ/drought", got)
	}
	// TC has an empty iso3 → falls back to CountryCodeByName("Mexico").
	if got := byID["gdacs:TC1001325"]; got.country != "MX" || got.kind != "cyclone" || got.severity != "high" {
		t.Errorf("TC1001325 = %+v, want MX/cyclone/high", got)
	}
}

func TestEventsEmptyBody(t *testing.T) {
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	evs, err := p.Events(context.Background(), time.Now().UTC().AddDate(0, 0, -30))
	if err != nil {
		t.Fatalf("empty GDACS response must not error: %v", err)
	}
	if len(evs) != 0 {
		t.Errorf("got %d events, want 0", len(evs))
	}
}

func TestAlertSeverity(t *testing.T) {
	cases := map[string]string{
		"Red":    "high",
		"RED":    "high",
		"Orange": "medium",
		"Green":  "low",
		"":       "low",
	}
	for in, want := range cases {
		if got := alertSeverity(in); got != want {
			t.Errorf("alertSeverity(%q) = %q, want %q", in, got, want)
		}
	}
}
