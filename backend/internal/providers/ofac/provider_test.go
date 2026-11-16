package ofac

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"moneybloom/internal/httpx"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return b
}

func newTestProvider(t *testing.T) *Provider {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/SDN.CSV":
			_, _ = w.Write(readFixture(t, "sdn.csv"))
		case "/ADD.CSV":
			_, _ = w.Write(readFixture(t, "add.csv"))
		case "/ALT.CSV":
			_, _ = w.Write(readFixture(t, "alt.csv"))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	p := New(httpx.New())
	p.base = srv.URL
	return p
}

func TestEntityType(t *testing.T) {
	cases := map[string]string{
		"individual": "individual",
		"vessel":     "vessel",
		"aircraft":   "aircraft",
		"-0-":        "entity",
		"-0- ":       "entity",
		"":           "entity",
		"ENTITY":     "entity",
	}
	for in, want := range cases {
		if got := entityType(in); got != want {
			t.Errorf("entityType(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSplitPrograms(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"-0-", nil},
		{"", nil},
		{"CUBA", []string{"CUBA"}},
		{"SDGT] [IRGC", []string{"SDGT", "IRGC"}},
		{"IRAN] [SDGT] [IRGC] [IFSR", []string{"IRAN", "SDGT", "IRGC", "IFSR"}},
		{"IRAN-CON-ARMS-EO] [RUSSIA-EO14024", []string{"IRAN-CON-ARMS-EO", "RUSSIA-EO14024"}},
	}
	for _, c := range cases {
		got := splitPrograms(c.in)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("splitPrograms(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestFlagCountry(t *testing.T) {
	cases := map[string]string{
		"Iran":      "IR",
		"Flag Iran": "IR",
		"Panama":    "PA",
		"-0-":       "",
		"":          "",
	}
	for in, want := range cases {
		if got := flagCountry(in); got != want {
			t.Errorf("flagCountry(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCountriesFromRemarks(t *testing.T) {
	got := countriesFromRemarks("POB Tehran, Iran; nationality Iran; citizen United States; nationality possibly Egypt.")
	want := []string{"IR", "US", "EG"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("countriesFromRemarks = %v, want %v", got, want)
	}
}

func TestTruncate(t *testing.T) {
	s := strings.Repeat("a b ", 100)
	got := truncate(s, 240)
	if len([]rune(got)) > 241 {
		t.Errorf("truncate exceeded budget: %d runes", len([]rune(got)))
	}
	if !strings.HasSuffix(got, "…") {
		t.Errorf("truncated string missing ellipsis: %q", got)
	}
	if truncate("short", 240) != "short" {
		t.Errorf("short string must be untouched")
	}
}

func TestSanctionsByCountry(t *testing.T) {
	p := newTestProvider(t)
	idx, err := p.SanctionsByCountry(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	cu := idx["CU"]
	if cu == nil {
		t.Fatal("missing CU")
	}
	if cu.Total != 2 || cu.Entities != 2 || cu.Individuals != 0 {
		t.Errorf("CU = total %d entities %d individuals %d, want 2/2/0", cu.Total, cu.Entities, cu.Individuals)
	}
	if cu.Source != "ofac" {
		t.Errorf("CU source = %q", cu.Source)
	}
	if cu.FetchedAt.IsZero() {
		t.Error("CU FetchedAt zero")
	}
	// Programs: CUBA=2 (36, 3751), CUBA-EO14404=1 (3751).
	if len(cu.Programs) != 2 || cu.Programs[0].Name != "CUBA" || cu.Programs[0].Count != 2 {
		t.Errorf("CU programs = %+v", cu.Programs)
	}

	ir := idx["IR"]
	if ir == nil {
		t.Fatal("missing IR")
	}
	if ir.Total != 3 || ir.Entities != 1 || ir.Individuals != 1 || ir.Vessels != 1 {
		t.Errorf("IR = total %d entities %d individuals %d vessels %d, want 3/1/1/1",
			ir.Total, ir.Entities, ir.Individuals, ir.Vessels)
	}
	// IRAN program appears on 4632 and 15036.
	for _, nc := range ir.Programs {
		if nc.Name == "IRAN" && nc.Count != 2 {
			t.Errorf("IR IRAN program count = %d, want 2", nc.Count)
		}
	}

	pk := idx["PK"]
	if pk == nil || pk.Total != 1 || pk.Individuals != 1 {
		t.Errorf("PK = %+v, want total 1 individual 1", pk)
	}
	ae := idx["AE"]
	if ae == nil || ae.Total != 1 {
		t.Errorf("AE = %+v, want total 1", ae)
	}

	// The aircraft (15432) has no country, so it must not appear anywhere.
	for _, cs := range idx {
		if cs.Aircraft != 0 {
			t.Errorf("aircraft entry leaked into %s", cs.Country)
		}
	}
}

func TestSampleOrdering(t *testing.T) {
	p := newTestProvider(t)
	idx, err := p.SanctionsByCountry(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	cu := idx["CU"]
	if len(cu.Sample) != 2 {
		t.Fatalf("CU sample = %d, want 2", len(cu.Sample))
	}
	// Both entities, alphabetical by name.
	if cu.Sample[0].Name > cu.Sample[1].Name {
		t.Errorf("sample not alphabetical: %q, %q", cu.Sample[0].Name, cu.Sample[1].Name)
	}
}

func TestSearchRanking(t *testing.T) {
	p := newTestProvider(t)

	// Exact match on name.
	hits, err := p.SearchSanctions(context.Background(), "ARTAVIL", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].ID != 15036 || hits[0].Type != "vessel" {
		t.Fatalf("ARTAVIL search = %+v", hits)
	}
	if !reflect.DeepEqual(hits[0].Countries, []string{"IR"}) {
		t.Errorf("ARTAVIL countries = %v, want [IR]", hits[0].Countries)
	}

	// Alias-only hit: "NAVAI" is an alias of 9754.
	hits, err = p.SearchSanctions(context.Background(), "NAVAI", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0].ID != 9754 {
		t.Fatalf("NAVAI alias search = %+v", hits)
	}
	if !reflect.DeepEqual(hits[0].Countries, []string{"AE", "IR", "PK"}) {
		t.Errorf("NAWAY countries = %v, want [AE IR PK]", hits[0].Countries)
	}

	// "BANK" prefix matches the primary name (rank 1) before any substring.
	hits, err = p.SearchSanctions(context.Background(), "bank", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) == 0 || hits[0].ID != 4632 {
		t.Fatalf("bank search = %+v", hits)
	}

	// Case-insensitive, limit respected.
	hits, err = p.SearchSanctions(context.Background(), "ARTAVIL", 1)
	if err != nil || len(hits) != 1 {
		t.Fatalf("limited search = %v / %v", hits, err)
	}

	// No match.
	hits, err = p.SearchSanctions(context.Background(), "zzzznothing", 10)
	if err != nil || len(hits) != 0 {
		t.Fatalf("no-match search = %v / %v", hits, err)
	}
}

func TestSearchEmpty(t *testing.T) {
	p := newTestProvider(t)
	hits, err := p.SearchSanctions(context.Background(), "  ", 10)
	if err != nil || len(hits) != 0 {
		t.Fatalf("empty query = %v / %v", hits, err)
	}
}

func TestRemarksTrimmed(t *testing.T) {
	p := newTestProvider(t)
	hits, err := p.SearchSanctions(context.Background(), "BANK MARKAZI JOMHOURI", 1)
	if err != nil || len(hits) != 1 {
		t.Fatalf("search = %v / %v", hits, err)
	}
	if len([]rune(hits[0].Remarks)) > 241 {
		t.Errorf("remarks not trimmed: %d runes", len([]rune(hits[0].Remarks)))
	}
}
