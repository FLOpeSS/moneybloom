package who

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	p.now = func() time.Time { return time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC) }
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
		_, _ = w.Write(readFixture(t, "news.json"))
	}))

	evs, err := p.Events(context.Background(), time.Now())
	if err != nil {
		t.Fatal(err)
	}

	// Kept: Ethiopia, Cambodia, Senegal, Bangladesh, India, Timor-Leste.
	// Skipped: multi-country (DON005, DON008), older than 90 days (DON009).
	if len(evs) != 6 {
		t.Fatalf("got %d events, want 6: %+v", len(evs), evs)
	}

	byID := map[string]market.GeoEvent{}
	for _, e := range evs {
		if e.Kind != "outbreak" || e.Source != "who" {
			t.Errorf("kind/source = %q/%q", e.Kind, e.Source)
		}
		if !e.Approx {
			t.Errorf("who event must be Approx: %+v", e)
		}
		if !strings.HasPrefix(e.ID, "who:") {
			t.Errorf("id = %q, want who: prefix", e.ID)
		}
		byID[e.ID] = e
	}

	cases := []struct {
		id, country, severity string
	}{
		{"who:2026-DON001", "ET", "high"},
		{"who:2026-DON002", "KH", "high"},
		{"who:2026-DON003", "SN", "high"},
		{"who:2026-DON004", "BD", "medium"},
		{"who:2026-DON006", "IN", "high"},
		{"who:2026-DON007", "TL", "medium"},
	}
	for _, c := range cases {
		e, ok := byID[c.id]
		if !ok {
			t.Errorf("missing %s", c.id)
			continue
		}
		if e.Country != c.country || e.Severity != c.severity {
			t.Errorf("%s = %q/%q, want %q/%q", c.id, e.Country, e.Severity, c.country, c.severity)
		}
		wantURL := "https://www.who.int/emergencies/disease-outbreak-news/item/" + strings.TrimPrefix(c.id, "who:")
		if e.URL != wantURL {
			t.Errorf("%s URL = %q, want %q", c.id, e.URL, wantURL)
		}
		if e.Lat == 0 && e.Lon == 0 {
			t.Errorf("%s missing centroid", c.id)
		}
	}

	for _, id := range []string{"who:2026-DON005", "who:2026-DON008", "who:2026-DON009"} {
		if _, ok := byID[id]; ok {
			t.Errorf("%s should have been skipped", id)
		}
	}
}

func TestCountryFromTitle(t *testing.T) {
	cases := map[string]string{
		"Marburg virus disease - Ethiopia":                  "Ethiopia",
		"Avian Influenza A(H5N1) \u2013 Cambodia":           "Cambodia",
		"Yellow fever \u2014 Senegal":                       "Senegal",
		"Measles - Bangladesh":                              "Bangladesh",
		"Marburg virus disease- Ethiopia":                   "Ethiopia",
		"Avian Influenza A(H5N5)- United States of America": "United States of America",
		"Rabies - Timor-Leste":                              "Timor-Leste",
		"Ebola disease caused by Bundibugyo virus, Democratic Republic of the Congo, Kenya and Nigeria": "",
		"Cholera \u2013 Multi-country with a focus on countries experiencing current surges":            "Multi-country with a focus on countries experiencing current surges",
	}
	for in, want := range cases {
		if got := countryFromTitle(in); got != want {
			t.Errorf("countryFromTitle(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDiseaseSeverity(t *testing.T) {
	cases := map[string]string{
		"Ebola disease caused by Bundibugyo virus - Democratic Republic of the Congo": "high",
		"Marburg virus disease - Ethiopia":                                            "high",
		"Cholera - Bangladesh":                                                        "high",
		"Middle East respiratory syndrome coronavirus - Saudi Arabia":                 "high",
		"Nipah virus disease - India":                                                 "high",
		"Avian Influenza A(H5N1) - Cambodia":                                          "high",
		"Yellow fever - Senegal":                                                      "high",
		"Mpox clade I - Tanzania":                                                     "high",
		"Mpox (clade II) - Nigeria":                                                   "medium",
		"Measles - Bangladesh":                                                        "medium",
		"Rabies - Timor-Leste":                                                        "medium",
	}
	for in, want := range cases {
		if got := diseaseSeverity(in); got != want {
			t.Errorf("diseaseSeverity(%q) = %q, want %q", in, got, want)
		}
	}
}
