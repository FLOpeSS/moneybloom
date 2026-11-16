package ioda

import (
	"context"
	"encoding/json"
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

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return b
}

func TestMapSeverity(t *testing.T) {
	cases := []struct {
		in  string
		sev string
		ok  bool
	}{
		{"critical", "high", true},
		{"warning", "medium", true},
		{"normal", "", false},
		{"", "low", true},
		{"bogus", "low", true},
	}
	for _, c := range cases {
		sev, ok := mapSeverity(c.in)
		if sev != c.sev || ok != c.ok {
			t.Errorf("mapSeverity(%q) = %q/%v, want %q/%v", c.in, sev, ok, c.sev, c.ok)
		}
	}
}

func TestDatasourceName(t *testing.T) {
	cases := map[string]string{
		"bgp":           "BGP",
		"ping-slash24":  "active probing",
		"merit-nt":      "network telescope",
		"gtr":           "Google Transparency Report",
		"unknown-thing": "unknown-thing",
	}
	for in, want := range cases {
		if got := datasourceName(in); got != want {
			t.Errorf("datasourceName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestEventsFixture(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/outages/alerts") {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(readFixture(t, "alerts.json"))
	}))
	defer srv.Close()

	p := New(httpx.New())
	p.base = srv.URL

	evs, err := p.Events(context.Background(), time.Now().Add(-30*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) != 2 {
		t.Fatalf("got %d events, want 2 (CM and IQ, merged; EC normal + GG no-centroid skipped): %+v", len(evs), evs)
	}

	byCountry := map[string]int{}
	for _, e := range evs {
		byCountry[e.Country]++
		if e.Kind != "outage" || e.Source != "ioda" || !e.Approx {
			t.Errorf("event kind/source/approx wrong: %+v", e)
		}
		if e.Severity != "high" {
			t.Errorf("severity = %q, want high (critical)", e.Severity)
		}
		if e.URL != "https://ioda.inetintel.cc.gatech.edu/country/"+e.Country {
			t.Errorf("url = %q", e.URL)
		}
	}
	if byCountry["CM"] != 1 || byCountry["IQ"] != 1 {
		t.Errorf("byCountry = %v, want CM=1 IQ=1", byCountry)
	}

	// CM: earliest alert start, most-severe datasource.
	cm := find(evs, "CM")
	if cm.Time.Unix() != 1764112200 {
		t.Errorf("CM time = %d, want 1764112200", cm.Time.Unix())
	}
	if cm.Lat != 4.585 || cm.Lon != 12.473 {
		t.Errorf("CM centroid = %v/%v, want 4.585/12.473", cm.Lat, cm.Lon)
	}
	if !strings.Contains(cm.Title, "Cameroon") || !strings.Contains(cm.Title, "active probing") {
		t.Errorf("CM title = %q", cm.Title)
	}
	iq := find(evs, "IQ")
	if iq.Time.Unix() != 1764252900 {
		t.Errorf("IQ time = %d, want 1764252900", iq.Time.Unix())
	}
	if !strings.Contains(iq.Title, "BGP") {
		t.Errorf("IQ title = %q", iq.Title)
	}
}

func TestEventsMergeAndSplit(t *testing.T) {
	base := int64(1764000000)
	resp := map[string]any{"data": []map[string]any{
		alert("SY", "Syria", base, "warning", "bgp"),
		alert("SY", "Syria", base+3600, "critical", "ping-slash24"),
		alert("IQ", "Iraq", base, "critical", "bgp"),
		alert("IQ", "Iraq", base+7*3600, "critical", "bgp"),
	}}
	b, _ := json.Marshal(resp)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(b)
	}))
	defer srv.Close()

	p := New(httpx.New())
	p.base = srv.URL

	evs, err := p.Events(context.Background(), time.Now().Add(-30*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	// SY: two alerts within 6h merge into one (critical wins over warning).
	// IQ: two alerts 7h apart stay split.
	if len(evs) != 3 {
		t.Fatalf("got %d events, want 3 (SY merged, IQ split): %+v", len(evs), evs)
	}
	sy := find(evs, "SY")
	if sy.Severity != "high" {
		t.Errorf("SY severity = %q, want high (critical beats warning)", sy.Severity)
	}
	if !strings.Contains(sy.Title, "active probing") {
		t.Errorf("SY title = %q, want most-severe datasource", sy.Title)
	}
	iq := 0
	for _, e := range evs {
		if e.Country == "IQ" {
			iq++
		}
	}
	if iq != 2 {
		t.Errorf("IQ events = %d, want 2 (7h apart must not merge)", iq)
	}
}

func alert(code, name string, t int64, level, ds string) map[string]any {
	return map[string]any{
		"datasource": ds,
		"entity": map[string]any{
			"code": code,
			"name": name,
			"type": "country",
		},
		"time":  t,
		"level": level,
	}
}

func find(evs []market.GeoEvent, country string) market.GeoEvent {
	for _, e := range evs {
		if e.Country == country {
			return e
		}
	}
	return market.GeoEvent{}
}
