package gdelt

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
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

// testRow builds a 61-column row that passes all filters, with overrides.
func testRow(overrides map[int]string) []string {
	row := make([]string, 61)
	row[colGlobalEventID] = "1"
	row[colEventRootCode] = "19"
	row[colNumMentions] = "10"
	row[colNumSources] = "1"
	row[colActionGeoType] = "4"
	row[colActionGeoFull] = "Test City, Test Country"
	row[colActionGeoCC] = "GM" // FIPS Germany → ISO DE
	row[colActionGeoLat] = "1.234"
	row[colActionGeoLon] = "5.678"
	row[colDateAdded] = "20261116163000"
	row[colSourceURL] = "https://example.com/article"
	for k, v := range overrides {
		row[k] = v
	}
	return row
}

func TestRootMeta(t *testing.T) {
	cases := []struct {
		root             string
		kind, sev, label string
		ok               bool
	}{
		{"14", "protest", "low", "Protest", true},
		{"18", "conflict", "medium", "Assault", true},
		{"19", "conflict", "medium", "Armed clash", true},
		{"20", "conflict", "high", "Mass violence", true},
		{"01", "", "", "", false},
		{"", "", "", "", false},
	}
	for _, c := range cases {
		kind, sev, label, ok := rootMeta(c.root)
		if ok != c.ok || kind != c.kind || sev != c.sev || label != c.label {
			t.Errorf("rootMeta(%q) = %q/%q/%q/%v, want %q/%q/%q/%v", c.root, kind, sev, label, ok, c.kind, c.sev, c.label, c.ok)
		}
	}
}

func TestMapRowMapping(t *testing.T) {
	e, ok := mapRow(testRow(nil))
	if !ok {
		t.Fatal("expected row to be kept")
	}
	if e.ev.ID != "gdelt:1" || e.ev.Kind != "conflict" || e.ev.Severity != "medium" {
		t.Errorf("id/kind/sev = %q/%q/%q", e.ev.ID, e.ev.Kind, e.ev.Severity)
	}
	if e.ev.Title != "Armed clash — Test City, Test Country" {
		t.Errorf("title = %q", e.ev.Title)
	}
	if e.ev.Country != "DE" {
		t.Errorf("country = %q, want DE", e.ev.Country)
	}
	if e.ev.Lat != 1.234 || e.ev.Lon != 5.678 {
		t.Errorf("lat/lon = %v/%v", e.ev.Lat, e.ev.Lon)
	}
	if !e.ev.Unverified || e.ev.Source != "gdelt" {
		t.Errorf("unverified/source = %v/%q", e.ev.Unverified, e.ev.Source)
	}
	want := time.Date(2026, 11, 16, 16, 30, 0, 0, time.UTC)
	if !e.ev.Time.Equal(want) {
		t.Errorf("time = %v, want %v", e.ev.Time, want)
	}
}

func TestMapRowFIPSToISO2(t *testing.T) {
	cases := map[string]string{
		"GM": "DE", // Germany
		"RS": "RU", // Russia
		"UK": "GB", // United Kingdom
		"CH": "CN", // China
		"IS": "IL", // Israel
		"UP": "UA", // Ukraine
		"KN": "KP", // North Korea
	}
	for fips, want := range cases {
		e, ok := mapRow(testRow(map[int]string{colActionGeoCC: fips}))
		if !ok {
			t.Fatalf("fips %q: row dropped", fips)
		}
		if e.ev.Country != want {
			t.Errorf("fips %q → %q, want %q", fips, e.ev.Country, want)
		}
	}
}

func TestMapRowFilters(t *testing.T) {
	// Non-target root code.
	if _, ok := mapRow(testRow(map[int]string{colEventRootCode: "01"})); ok {
		t.Error("root 01 must be dropped")
	}
	// Country-level only (ActionGeo_Type == 1).
	if _, ok := mapRow(testRow(map[int]string{colActionGeoType: "1"})); ok {
		t.Error("ActionGeo_Type 1 must be dropped")
	}
	// No lat/lon.
	if _, ok := mapRow(testRow(map[int]string{colActionGeoLat: "", colActionGeoLon: ""})); ok {
		t.Error("missing coordinates must be dropped")
	}
	// Quality: sources < 2 and mentions < 5.
	if _, ok := mapRow(testRow(map[int]string{colNumSources: "1", colNumMentions: "4"})); ok {
		t.Error("low mentions/sources must be dropped")
	}
	// Quality: NumSources >= 2 passes even with low mentions.
	if _, ok := mapRow(testRow(map[int]string{colNumSources: "2", colNumMentions: "1"})); !ok {
		t.Error("NumSources >= 2 must pass")
	}
	// Root 20 maps to high severity.
	e, ok := mapRow(testRow(map[int]string{colEventRootCode: "20"}))
	if !ok || e.ev.Severity != "high" || e.ev.Title != "Mass violence — Test City, Test Country" {
		t.Errorf("root 20 = %+v/%v", e, ok)
	}
}

func TestDedupInsert(t *testing.T) {
	p := New(httpx.New())
	day := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)

	mk := func(id string, root string, lat, lon float64, url string, mentions int) *event {
		return &event{
			mentions: mentions,
			urlKey:   url,
			sigKey:   sigKey(root, lat, lon, day),
			ev:       market.GeoEvent{ID: "gdelt:" + id},
		}
	}

	// Same SOURCEURL: higher mentions win.
	p.insert(mk("a", "19", 1, 1, "http://x/1", 5))
	p.insert(mk("b", "19", 2, 2, "http://x/1", 10))
	if len(p.events) != 1 || p.events["b"] == nil {
		t.Fatalf("URL dedup wrong: %+v", keys(p))
	}

	// Same location/root/day signature: higher mentions win.
	p.insert(mk("c", "19", 1, 1, "http://x/2", 2))
	p.insert(mk("d", "19", 1, 1, "http://x/3", 7))
	if p.events["c"] != nil || p.events["d"] == nil {
		t.Fatalf("signature dedup wrong: %+v", keys(p))
	}

	// Equal mentions: first-seen wins.
	p.insert(mk("e", "19", 5, 5, "http://x/4", 3))
	p.insert(mk("f", "19", 5, 5, "http://x/4", 3))
	if p.events["e"] == nil || p.events["f"] != nil {
		t.Fatalf("tie-break wrong: %+v", keys(p))
	}
}

func keys(p *Provider) []string {
	out := make([]string, 0, len(p.events))
	for k := range p.events {
		out = append(out, k)
	}
	return out
}

func TestParseZipPipeline(t *testing.T) {
	p := New(httpx.New())
	p.now = func() time.Time { return time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC) }

	rows, err := parseZip(readFixture(t, "sample.zip"))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if e, ok := mapRow(r); ok {
			p.insert(e)
		}
	}

	if len(p.events) != 22 {
		t.Fatalf("got %d events, want 22", len(p.events))
	}

	// FIPS mapping on real data.
	if p.events["1333413312"].ev.Country != "CN" {
		t.Errorf("China FIPS → %q, want CN", p.events["1333413312"].ev.Country)
	}
	if p.events["1333414359"].ev.Country != "RU" {
		t.Errorf("Russia FIPS → %q, want RU", p.events["1333414359"].ev.Country)
	}
	if p.events["1333413553"].ev.Country != "PS" {
		t.Errorf("Gaza FIPS → %q, want PS", p.events["1333413553"].ev.Country)
	}

	// Dedup: the Amman trio collapses to the highest-mention event.
	if p.events["1333413094"] == nil {
		t.Error("Amman winner missing")
	}
	for _, id := range []string{"1333414157", "1333414158"} {
		if p.events[id] != nil {
			t.Errorf("Amman duplicate %s not deduped", id)
		}
	}

	var protest, conflict int
	for _, e := range p.events {
		switch e.ev.Kind {
		case "protest":
			protest++
		case "conflict":
			conflict++
		}
	}
	if protest != 4 || conflict != 18 {
		t.Errorf("protest/conflict = %d/%d, want 4/18", protest, conflict)
	}
}

func TestBackfillTimes(t *testing.T) {
	latest := time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC)
	got := backfillTimes(latest, 5)
	want := []string{"20261116000000", "20261115234500", "20261115233000", "20261115231500", "20261115230000"}
	for i, w := range want {
		if fileName(got[i]) != w+".export.CSV.zip" {
			t.Errorf("backfill[%d] = %s, want %s", i, fileName(got[i]), w+".export.CSV.zip")
		}
	}

	// Hour boundary: 16:30 → 16:15 → 16:00 → 15:45.
	latest = time.Date(2026, 11, 16, 16, 30, 0, 0, time.UTC)
	got = backfillTimes(latest, 4)
	want = []string{"20261116163000", "20261116161500", "20261116160000", "20261116154500"}
	for i, w := range want {
		if fileName(got[i]) != w+".export.CSV.zip" {
			t.Errorf("backfill[%d] = %s, want %s", i, fileName(got[i]), w+".export.CSV.zip")
		}
	}
}

func TestParseLastUpdate(t *testing.T) {
	body := []byte("109875 e5712ba9e9fdd23f2a311053b269057d http://data.gdeltproject.org/gdeltv2/20261116163000.export.CSV.zip\n" +
		"146752 0ec6be96423bb95b4f29c05c88876f44 http://data.gdeltproject.org/gdeltv2/20261116163000.mentions.CSV.zip\n")
	u, err := parseLastUpdate(body)
	if err != nil {
		t.Fatal(err)
	}
	ts, err := fileTimestamp(u)
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2026, 11, 16, 16, 30, 0, 0, time.UTC); !ts.Equal(want) {
		t.Errorf("timestamp = %v, want %v", ts, want)
	}
}

func TestEventsNotRedownload(t *testing.T) {
	fixture := readFixture(t, "sample.zip")
	var zipRequests int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/lastupdate.txt" {
			_, _ = w.Write([]byte("1 00000000000000000000000000000000 http://data.gdeltproject.org/gdeltv2/20261116163000.export.CSV.zip\n"))
			return
		}
		if strings.HasSuffix(r.URL.Path, ".export.CSV.zip") {
			atomic.AddInt64(&zipRequests, 1)
			_, _ = w.Write(fixture)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	p := New(httpx.New())
	p.base = srv.URL
	p.backfill = 2
	p.now = func() time.Time { return time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC) }

	for i := 0; i < 2; i++ {
		if _, err := p.Events(context.Background(), time.Time{}); err != nil {
			t.Fatal(err)
		}
	}
	if got := atomic.LoadInt64(&zipRequests); got != 2 {
		t.Errorf("zip files requested %d times, want 2 (already-processed files must not be re-downloaded)", got)
	}
}

func TestCleanPlace(t *testing.T) {
	for in, want := range map[string]string{
		"Dnipro, Ukraine (general), Ukraine": "Dnipro, Ukraine",
		"Beijing, Beijing, China":            "Beijing, China",
		"Florida, United States":             "Florida, United States",
	} {
		if got := cleanPlace(in); got != want {
			t.Errorf("cleanPlace(%q) = %q, want %q", in, got, want)
		}
	}
}
