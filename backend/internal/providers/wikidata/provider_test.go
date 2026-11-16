package wikidata

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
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
	p.sparql = srv.URL + "/sparql"
	p.wiki = srv.URL + "/page/summary"
	return p
}

func writeFixture(t *testing.T, w http.ResponseWriter, name string, contentType string) {
	t.Helper()
	w.Header().Set("Content-Type", contentType)
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write(b)
}

// brHandler routes the three SPARQL queries and the Wikipedia summary to the
// captured Brazilian fixtures, distinguished by query shape and path.
func brHandler(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/sparql":
			q := r.URL.Query().Get("query")
			switch {
			case strings.Contains(q, "wdt:P47 "):
				writeFixture(t, w, "borders_br.json", "application/sparql-results+json")
			case strings.Contains(q, "wdt:P463 "):
				writeFixture(t, w, "memberships_br.json", "application/sparql-results+json")
			case strings.Contains(q, "wdt:P194 "):
				writeFixture(t, w, "politics_br.json", "application/sparql-results+json")
			default:
				writeFixture(t, w, "scalars_br.json", "application/sparql-results+json")
			}
		case strings.HasPrefix(r.URL.Path, "/page/summary/"):
			writeFixture(t, w, "summary_br.json", "application/json")
		default:
			http.NotFound(w, r)
		}
	}
}

func TestCountryProfile(t *testing.T) {
	old := now
	now = func() time.Time { return time.Date(2023, 6, 1, 0, 0, 0, 0, time.UTC) }
	t.Cleanup(func() { now = old })

	p := newTestProvider(t, brHandler(t))

	prof, err := p.CountryProfile(context.Background(), market.Country{Code: "BR", Name: "Brazil"})
	if err != nil {
		t.Fatal(err)
	}

	if prof.Code != "BR" || prof.Source != "wikidata" {
		t.Errorf("code=%q source=%q", prof.Code, prof.Source)
	}
	if prof.Name != "Brazil" {
		t.Errorf("name = %q", prof.Name)
	}
	// No @en official name on Wikidata for Brazil → falls back to the pt literal.
	if prof.OfficialName != "República Federativa do Brasil" {
		t.Errorf("official name = %q", prof.OfficialName)
	}
	if prof.Capital != "Brasília" {
		t.Errorf("capital = %q", prof.Capital)
	}
	if prof.HeadOfState != "Luiz Inácio Lula da Silva" {
		t.Errorf("head of state = %q", prof.HeadOfState)
	}
	if prof.HeadOfGovernment != "Luiz Inácio Lula da Silva" {
		t.Errorf("head of government = %q", prof.HeadOfGovernment)
	}
	// Three government forms joined, sorted alphabetically.
	if prof.Government != "federal republic, presidential system, representative democracy" {
		t.Errorf("government = %q", prof.Government)
	}
	if prof.Population != 214211951 {
		t.Errorf("population = %d (want latest 214211951)", prof.Population)
	}
	if prof.AreaKm2 != 8509360.85 {
		t.Errorf("area = %v", prof.AreaKm2)
	}
	if !reflect.DeepEqual(prof.Languages, []string{"Portuguese"}) {
		t.Errorf("languages = %v", prof.Languages)
	}
	if !reflect.DeepEqual(prof.Currencies, []string{"Brazilian real"}) {
		t.Errorf("currencies = %v", prof.Currencies)
	}
	if prof.CallingCode != "+55" {
		t.Errorf("calling code = %q", prof.CallingCode)
	}
	if prof.TLD != ".br" {
		t.Errorf("tld = %q", prof.TLD)
	}
	if prof.DrivingSide != "right" {
		t.Errorf("driving side = %q", prof.DrivingSide)
	}
	// Q5390 (UTC−05, no English label) is dropped.
	if !reflect.DeepEqual(prof.TimeZones, []string{"UTC−02:00", "UTC−03:00", "UTC−04:00"}) {
		t.Errorf("time zones = %q", prof.TimeZones)
	}
	if prof.FlagURL != "https://commons.wikimedia.org/wiki/Special:FilePath/Flag%20of%20Brazil.svg" {
		t.Errorf("flag url = %q", prof.FlagURL)
	}
	if prof.Lat != -14.0 || prof.Lon != -53.0 {
		t.Errorf("lat/lon = %v/%v", prof.Lat, prof.Lon)
	}
	if prof.WikipediaURL != "https://en.wikipedia.org/wiki/Brazil" {
		t.Errorf("wikipedia url = %q", prof.WikipediaURL)
	}
	if prof.Summary == "" {
		t.Error("summary is empty")
	}

	// Borders: only neighbours with an ISO2, sorted by name.
	if len(prof.Borders) != 11 {
		t.Fatalf("borders = %d, want 11", len(prof.Borders))
	}
	if prof.Borders[0] != (market.CountryRef{Code: "AR", Name: "Argentina"}) {
		t.Errorf("first border = %+v", prof.Borders[0])
	}
	if prof.Borders[len(prof.Borders)-1].Code != "VE" {
		t.Errorf("last border = %+v", prof.Borders[len(prof.Borders)-1])
	}

	// Memberships: only the notable organisations, clean names, sorted.
	wantMemberships := []string{"BRICS", "G20", "Mercosur", "OAS", "UN", "WTO"}
	if !reflect.DeepEqual(prof.Memberships, wantMemberships) {
		t.Errorf("memberships = %v, want %v", prof.Memberships, wantMemberships)
	}

	// Politics: legislature, ruling parties, and last/next national elections.
	if prof.Legislature != "National Congress of Brazil" {
		t.Errorf("legislature = %q", prof.Legislature)
	}
	if !reflect.DeepEqual(prof.RulingParties, []string{"Workers' Party"}) {
		t.Errorf("ruling parties = %v", prof.RulingParties)
	}
	if prof.LastElection == nil {
		t.Fatal("last election is nil")
	}
	if prof.LastElection.Name != "2022 Brazilian parliamentary election" ||
		prof.LastElection.Date != "2022-10-02" {
		t.Errorf("last election = %+v", prof.LastElection)
	}
	if prof.LastElection.URL == "" {
		t.Errorf("last election url should be set, got %q", prof.LastElection.URL)
	}
	if prof.NextElection == nil {
		t.Fatal("next election is nil")
	}
	if prof.NextElection.Name != "2026 Brazilian parliamentary election" ||
		prof.NextElection.Date != "2026-10-04" {
		t.Errorf("next election = %+v", prof.NextElection)
	}
	if prof.NextElection.URL != "" {
		t.Errorf("next election url should be empty, got %q", prof.NextElection.URL)
	}
}

func TestCountryProfileUnknown(t *testing.T) {
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/sparql-results+json")
		_, _ = w.Write([]byte(`{"head":{"vars":[]},"results":{"bindings":[]}}`))
	}))

	_, err := p.CountryProfile(context.Background(), market.Country{Code: "ZZ", Name: "Nowhere"})
	if !errors.Is(err, market.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestCountryProfileSummaryFailureTolerated(t *testing.T) {
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/page/summary/") {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		q := r.URL.Query().Get("query")
		switch {
		case strings.Contains(q, "wdt:P47 "):
			writeFixture(t, w, "borders_br.json", "application/sparql-results+json")
		case strings.Contains(q, "wdt:P463 "):
			writeFixture(t, w, "memberships_br.json", "application/sparql-results+json")
		default:
			writeFixture(t, w, "scalars_br.json", "application/sparql-results+json")
		}
	}))

	prof, err := p.CountryProfile(context.Background(), market.Country{Code: "BR", Name: "Brazil"})
	if err != nil {
		t.Fatal(err)
	}
	if prof.Summary != "" {
		t.Errorf("summary should be empty on failure, got %q", prof.Summary)
	}
	if prof.Name != "Brazil" {
		t.Errorf("name = %q", prof.Name)
	}
}

func TestParsePoliticsNoElection(t *testing.T) {
	b, err := os.ReadFile("testdata/politics_none.json")
	if err != nil {
		t.Fatal(err)
	}
	var res sparqlResult
	if err := json.Unmarshal(b, &res); err != nil {
		t.Fatal(err)
	}

	leg, parties, last, next := parsePolitics(&res, time.Date(2023, 6, 1, 0, 0, 0, 0, time.UTC))
	if leg != "National Congress of Brazil" {
		t.Errorf("legislature = %q", leg)
	}
	if !reflect.DeepEqual(parties, []string{"Workers' Party"}) {
		t.Errorf("parties = %v", parties)
	}
	if last != nil || next != nil {
		t.Errorf("last/next should be nil with no elections, got %+v / %+v", last, next)
	}
}
