package worldbank

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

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
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestCountriesFiltersAggregates(t *testing.T) {
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/country" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(readFixture(t, "countries.json"))
	}))

	cs, err := p.Countries(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	// fixture has BR, AW, US (real) + ZH (aggregate) → 3 kept.
	if len(cs) != 3 {
		t.Fatalf("got %d countries, want 3", len(cs))
	}
	var br market.Country
	for _, c := range cs {
		if c.Code == "BR" {
			br = c
		}
		if c.Code == "ZH" {
			t.Error("aggregate ZH should be filtered out")
		}
	}
	if br.Code != "BR" || br.ISO3 != "BRA" || br.Name != "Brazil" {
		t.Errorf("BR mapping = %+v", br)
	}
	if br.Region != "Latin America & Caribbean" {
		t.Errorf("BR region = %q, want trimmed 'Latin America & Caribbean'", br.Region)
	}
	if br.Income != "Upper middle income" || br.Capital != "Brasilia" {
		t.Errorf("BR income/capital = %q/%q", br.Income, br.Capital)
	}
	if cs[0].Currency != "" || cs[0].ETF != "" {
		t.Error("Country should leave Currency/ETF empty (service enriches)")
	}
}

// bulkServer serves the countries list and the bulk GDP dataset; every other
// indicator fails, to exercise partial availability.
func bulkServer(t *testing.T, hits *int) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/country":
			_, _ = w.Write(readFixture(t, "countries.json"))
		case "/country/all/indicator/NY.GDP.MKTP.CD":
			if hits != nil {
				*hits++
			}
			if r.URL.Query().Has("page") {
				t.Errorf("bulk query must not send page=1, got %s", r.URL.RawQuery)
			}
			_, _ = w.Write(readFixture(t, "bulk_gdp.json"))
		default:
			http.Error(w, "bad gateway", http.StatusBadGateway)
		}
	})
}

func TestCountryIndicatorsFromDataset(t *testing.T) {
	hits := 0
	p := newTestProvider(t, bulkServer(t, &hits))

	inds, err := p.CountryIndicators(context.Background(), "BR")
	if err != nil {
		t.Fatalf("partial failure should not error, got %v", err)
	}
	if len(inds) != 1 || inds[0].ID != market.IndGDP || inds[0].Source != "worldbank" {
		t.Fatalf("got %+v, want only gdp", inds)
	}
	pts := inds[0].Points
	for i := 1; i < len(pts); i++ {
		if pts[i-1].Date >= pts[i].Date {
			t.Fatalf("points not ascending: %+v", pts)
		}
	}
	for _, pt := range pts {
		if pt.Date == "2019" {
			t.Error("null 2019 value should have been dropped")
		}
	}

	// Second country and Latest reuse the same in-memory dataset.
	if _, err := p.CountryIndicators(context.Background(), "US"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Latest(context.Background(), market.IndGDP); err != nil {
		t.Fatal(err)
	}
	if hits != 1 {
		t.Errorf("bulk dataset fetched %d times, want 1", hits)
	}
}

func TestCountryIndicatorsUnknownCountry(t *testing.T) {
	p := newTestProvider(t, bulkServer(t, nil))
	_, err := p.CountryIndicators(context.Background(), "ZZ")
	if !errors.Is(err, market.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestCountryIndicatorsAllFail(t *testing.T) {
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/country" {
			_, _ = w.Write(readFixture(t, "countries.json"))
			return
		}
		http.Error(w, "bad gateway", http.StatusBadGateway)
	}))
	_, err := p.CountryIndicators(context.Background(), "BR")
	if err == nil || errors.Is(err, market.ErrNotFound) {
		t.Errorf("upstream outage must be an error, not not-found; got %v", err)
	}
}

func TestLatest(t *testing.T) {
	p := newTestProvider(t, bulkServer(t, nil))
	m, err := p.Latest(context.Background(), market.IndGDP)
	if err != nil {
		t.Fatal(err)
	}
	// fixture has BR, US (real) + ZH (aggregate) → 2 kept, aggregate dropped.
	if len(m) != 2 {
		t.Fatalf("got %d entries, want 2", len(m))
	}
	if _, ok := m["ZH"]; ok {
		t.Error("aggregate ZH should be filtered out of Latest")
	}
	if v := m["BR"]; v.Date != "2025" || v.Value <= 0 {
		t.Errorf("BR latest = %+v", v)
	}
}

func TestLatestUnsupported(t *testing.T) {
	p := New(httpx.New())
	_, err := p.Latest(context.Background(), market.IndPolicyRate)
	if !errors.Is(err, market.ErrUnsupported) {
		t.Errorf("err = %v, want ErrUnsupported", err)
	}
}

// TestCurrencyCoverage ensures every country code in the captured World Bank
// fixture has a market.CountryCurrency entry (the currency map is complete).
func TestCurrencyCoverage(t *testing.T) {
	var codes []string
	if err := json.Unmarshal(readFixture(t, "country_codes.json"), &codes); err != nil {
		t.Fatal(err)
	}
	if len(codes) < 200 {
		t.Fatalf("fixture too small: %d codes", len(codes))
	}
	for _, c := range codes {
		if market.CountryCurrency[c] == "" {
			t.Errorf("missing CountryCurrency for %q", c)
		}
	}
}

// The World Bank edge cache sometimes serves a truncated history for one URL
// variant; the provider must move on to the next variant.
func TestDatasetSkipsTruncatedVariant(t *testing.T) {
	calls := 0
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/country":
			_, _ = w.Write(readFixture(t, "countries.json"))
		case "/country/all/indicator/NY.GDP.MKTP.CD":
			calls++
			if calls == 1 {
				_, _ = w.Write(readFixture(t, "bulk_gdp_truncated.json"))
				return
			}
			_, _ = w.Write(readFixture(t, "bulk_gdp.json"))
		default:
			http.Error(w, "bad gateway", http.StatusBadGateway)
		}
	}))
	inds, err := p.CountryIndicators(context.Background(), "BR")
	if err != nil || len(inds) != 1 {
		t.Fatalf("got %v, %v", inds, err)
	}
	if n := len(inds[0].Points); n < 10 {
		t.Errorf("got %d points; truncated variant should have been skipped", n)
	}
	if calls != 2 {
		t.Errorf("variants tried = %d, want 2", calls)
	}
}
