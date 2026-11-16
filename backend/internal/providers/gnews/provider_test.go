package gnews

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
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
	return p
}

func TestCountryNews(t *testing.T) {
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		b, err := os.ReadFile("testdata/gnews_br.xml")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(b)
	}))

	items, err := p.CountryNews(context.Background(), market.Country{Code: "BR", Name: "Brazil"}, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("got %d items, want 3", len(items))
	}

	// Newest first: Reuters (Nov 15) leads the fixture.
	if items[0].Publisher != "Reuters" {
		t.Errorf("first publisher = %q", items[0].Publisher)
	}
	if items[0].Title != "Canada pledges up to $392.5 million for Brazil-led tropical forest fund" {
		t.Errorf("title not stripped: %q", items[0].Title)
	}
	if items[0].Title == "" || !strings.HasPrefix(items[0].URL, "https://news.google.com/") {
		t.Errorf("url = %q", items[0].URL)
	}
	if items[0].Source != "gnews" {
		t.Errorf("source = %q", items[0].Source)
	}
	if len(items[0].ID) != 12 {
		t.Errorf("id = %q, want 12 hex chars", items[0].ID)
	}

	want := time.Date(2026, 11, 15, 7, 12, 0, 0, time.UTC)
	if !items[0].Published.Equal(want) {
		t.Errorf("published = %v, want %v", items[0].Published, want)
	}
	if !items[0].Published.After(items[1].Published) {
		t.Error("items not newest-first")
	}
	// Japan Today's suffix is stripped too.
	if items[1].Title != "Japan beats Brazil 3-2 in friendly" || items[1].Publisher != "Japan Today" {
		t.Errorf("item[1] = %+v", items[1])
	}
}

func TestCountryNewsLimitAll(t *testing.T) {
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := os.ReadFile("testdata/gnews_br.xml")
		_, _ = w.Write(b)
	}))

	items, err := p.CountryNews(context.Background(), market.Country{Code: "BR", Name: "Brazil"}, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 5 {
		t.Fatalf("got %d items, want all 5", len(items))
	}
}

func TestCountryNewsEmpty(t *testing.T) {
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(`<?xml version="1.0"?><rss version="2.0"><channel></channel></rss>`))
	}))

	_, err := p.CountryNews(context.Background(), market.Country{Code: "BR", Name: "Brazil"}, 5)
	if !errors.Is(err, market.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestDisplayName(t *testing.T) {
	cases := map[string]string{
		"Korea, Rep.":               "South Korea",
		"Russian Federation":        "Russia",
		"Iran, Islamic Rep.":        "Iran",
		"Egypt, Arab Rep.":          "Egypt",
		"Turkiye":                   "Turkey",
		"Viet Nam":                  "Vietnam",
		"Venezuela, RB":             "Venezuela",
		"Yemen, Rep.":               "Yemen",
		"Congo, Dem. Rep.":          "DR Congo",
		"Lao PDR":                   "Laos",
		"Syrian Arab Republic":      "Syria",
		"Slovak Republic":           "Slovakia",
		"Hong Kong SAR, China":      "Hong Kong",
		"Gambia, The":               "Gambia",
		"Bahamas, The":              "Bahamas",
		"Micronesia, Fed. Sts.":     "Micronesia",
		"Korea, Dem. People's Rep.": "North Korea",
		"Kyrgyz Republic":           "Kyrgyzstan",
		"Brunei Darussalam":         "Brunei",
		"Brazil":                    "Brazil",
		"France":                    "France",
	}
	for in, want := range cases {
		if got := displayName(in); got != want {
			t.Errorf("displayName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCountryLocalNewsEdition(t *testing.T) {
	var got url.Values
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query()
		b, _ := os.ReadFile("testdata/gnews_br.xml")
		_, _ = w.Write(b)
	}))

	items, err := p.CountryLocalNews(context.Background(), market.Country{Code: "BR", Name: "Brazil"}, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 {
		t.Fatalf("got %d items, want 3", len(items))
	}
	if got.Get("hl") != "pt-BR" || got.Get("gl") != "BR" || got.Get("ceid") != "BR:pt-419" {
		t.Errorf("edition params hl=%q gl=%q ceid=%q", got.Get("hl"), got.Get("gl"), got.Get("ceid"))
	}
	if !strings.Contains(got.Get("q"), "Brasil") {
		t.Errorf("q = %q, want to contain the native name Brasil", got.Get("q"))
	}
}

func TestCountryLocalNewsFallback(t *testing.T) {
	var got url.Values
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query()
		b, _ := os.ReadFile("testdata/gnews_br.xml")
		_, _ = w.Write(b)
	}))

	// Antarctica has no local edition → English CountryNews fallback.
	_, err := p.CountryLocalNews(context.Background(), market.Country{Code: "AQ", Name: "Antarctica"}, 3)
	if err != nil {
		t.Fatal(err)
	}
	if got.Get("ceid") != "US:en" {
		t.Errorf("fallback ceid = %q, want US:en", got.Get("ceid"))
	}
	if !strings.Contains(got.Get("q"), "Antarctica") {
		t.Errorf("fallback q = %q, want to contain English name", got.Get("q"))
	}
}

func TestSearchNews(t *testing.T) {
	var got url.Values
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query()
		b, _ := os.ReadFile("testdata/gnews_br.xml")
		_, _ = w.Write(b)
	}))

	items, err := p.SearchNews(context.Background(), "oil prices", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("got %d items, want 2", len(items))
	}
	if got.Get("ceid") != "US:en" || got.Get("hl") != "en-US" || got.Get("gl") != "US" {
		t.Errorf("search params hl=%q gl=%q ceid=%q", got.Get("hl"), got.Get("gl"), got.Get("ceid"))
	}
	if !strings.Contains(got.Get("q"), "oil prices") {
		t.Errorf("q = %q, want to contain the query", got.Get("q"))
	}
}
