package travel

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"moneybloom/internal/httpx"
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

func TestParseLevel(t *testing.T) {
	cases := []struct {
		title string
		want  int
		ok    bool
	}{
		{"Iran - Level 4: Do Not Travel", 4, true},
		{"Germany - Level 2: Exercise Increased Caution", 2, true},
		{"Japan - Level 1: Exercise Normal Precautions", 1, true},
		{"Mexico Travel Advisory - Level 2: Exercise Increased Caution", 2, true},
		{"No level here", 0, false},
		{"", 0, false},
	}
	for _, c := range cases {
		got, ok := parseLevel(c.title)
		if got != c.want || ok != c.ok {
			t.Errorf("parseLevel(%q) = %d,%v want %d,%v", c.title, got, ok, c.want, c.ok)
		}
	}
}

func TestCleanSummary(t *testing.T) {
	in := "Do not travel<p>to <b>Iran&nbsp;</b>due to the risk of " +
		"<a href='/x.html'>terrorism</a>.</p>\n<ul><li>Leave now.</li></ul>"
	got := cleanSummary(in)
	if strings.Contains(got, "<") || strings.Contains(got, "&") {
		t.Errorf("cleanSummary left markup/entities: %q", got)
	}
	if !strings.Contains(got, "Do not travel to Iran due") {
		t.Errorf("cleanSummary lost content: %q", got)
	}
	if strings.Contains(got, "  ") || strings.Contains(got, "\t") || strings.Contains(got, "\n") {
		t.Errorf("cleanSummary did not collapse whitespace: %q", got)
	}
}

func TestTruncateWords(t *testing.T) {
	long := strings.Repeat("word ", 200)
	got := truncateWords(long, 600)
	if len([]rune(got)) > 600+len("…") {
		t.Errorf("truncateWords too long: %d runes", len([]rune(got)))
	}
	if !strings.HasSuffix(got, "…") {
		t.Errorf("truncateWords missing ellipsis: %q", got)
	}
	if strings.HasSuffix(got, " …") {
		t.Errorf("truncateWords kept trailing space before ellipsis: %q", got)
	}
	if got := truncateWords("short", 600); got != "short" {
		t.Errorf("truncateWords cut short string: %q", got)
	}
}

func TestAdvisoriesCodeMapping(t *testing.T) {
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/TravelAdvisories" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(readFixture(t, "advisories.json"))
	}))

	m, err := p.Advisories(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	// FIPS codes must be translated to ISO2, never leaked.
	if _, ok := m["GM"]; ok {
		t.Error("FIPS code GM leaked as a key; want ISO2 DE")
	}
	if _, ok := m["AS"]; ok {
		t.Error("FIPS code AS leaked as a key; want ISO2 AU")
	}
	for code, want := range map[string]int{
		"DE": 2, // Germany (FIPS GM)
		"AT": 1, // Austria (FIPS AU)
		"AU": 1, // Australia (FIPS AS)
		"ES": 2, // Spain (FIPS SP)
		"MX": 2, // Mexico (FIPS MX, unchanged)
		"IR": 4, // Iran
	} {
		adv, ok := m[code]
		if !ok {
			t.Errorf("missing advisory for %s", code)
			continue
		}
		if adv.Code != code {
			t.Errorf("advisory for %s has Code=%s", code, adv.Code)
		}
		if adv.Level != want {
			t.Errorf("%s level = %d, want %d", code, adv.Level, want)
		}
		if adv.Source != "travel" {
			t.Errorf("%s source = %q", code, adv.Source)
		}
	}

	if adv := m["DE"]; !strings.HasPrefix(adv.Title, "Germany") || adv.URL == "" || adv.Updated.IsZero() {
		t.Errorf("DE advisory incomplete: %+v", adv)
	}
	if adv := m["IR"]; adv.Summary == "" || len([]rune(adv.Summary)) > 600+1 {
		t.Errorf("IR summary empty or too long: %d runes", len([]rune(adv.Summary)))
	}
	if adv := m["IR"]; strings.Contains(adv.Summary, "<") || strings.Contains(adv.Summary, "&") {
		t.Errorf("IR summary not cleaned: %q", adv.Summary[:80])
	}
}

func TestAdvisoriesEmptyFeed(t *testing.T) {
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("[]"))
	}))
	if _, err := p.Advisories(context.Background()); err == nil {
		t.Error("empty feed must be an error")
	}
}
