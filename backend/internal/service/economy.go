package service

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"moneybloom/internal/cache"
	"moneybloom/internal/market"
)

// Economic statistics change monthly at most and the World Bank API is slow
// (1–12s), so these are cached for a long time and refreshed in background.
var (
	pCountries = cache.Policy{Fresh: 7 * 24 * time.Hour, Stale: 30 * 24 * time.Hour}
	pEconomy   = cache.Policy{Fresh: time.Hour, Stale: 7 * 24 * time.Hour} // cheap: worldbank holds datasets in memory
)

// Countries lists economies, enriched with currency and country ETF.
// The euro area ("XM") is added as a pseudo-country because it has one
// policy rate and one currency.
func (s *Service) Countries(ctx context.Context) ([]market.Country, error) {
	return cache.Get(ctx, s.c, "countries", pCountries, func(ctx context.Context) ([]market.Country, error) {
		cs, err := chain(ctx, s, "countries", s.economy, func(ctx context.Context, p market.EconomyProvider) ([]market.Country, error) {
			return p.Countries(ctx)
		})
		if err != nil {
			return nil, err
		}
		out := make([]market.Country, 0, len(cs)+1)
		for _, c := range cs {
			out = append(out, enrich(c))
		}
		out = append(out, enrich(market.Country{Code: "XM", Name: "Euro area", Region: "Europe & Central Asia"}))
		// Economies the World Bank does not list, but other sources (Wikidata,
		// Our World in Data, OFAC, GDELT, the map) cover.
		have := map[string]bool{}
		for _, c := range out {
			have[c.Code] = true
		}
		for _, c := range extraEconomies {
			if !have[c.Code] {
				out = append(out, enrich(c))
			}
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
		return out, nil
	})
}

func enrich(c market.Country) market.Country {
	c.Code = strings.ToUpper(c.Code)
	if c.Currency == "" {
		c.Currency = market.CountryCurrency[c.Code]
	}
	if c.ETF == "" {
		c.ETF = market.CountryETF[c.Code]
	}
	return c
}

func (s *Service) country(ctx context.Context, code string) (market.Country, error) {
	cs, err := s.Countries(ctx)
	if err != nil {
		return market.Country{}, err
	}
	for _, c := range cs {
		if c.Code == code {
			return c, nil
		}
	}
	return market.Country{}, market.ErrNotFound
}

// CountryEconomy returns every indicator's history for one country, plus
// its central-bank policy rate when covered.
func (s *Service) CountryEconomy(ctx context.Context, code string) (*market.CountryEconomy, error) {
	code = norm(code)
	return cache.Get(ctx, s.c, "economy:"+code, pEconomy, func(ctx context.Context) (*market.CountryEconomy, error) {
		c, err := s.country(ctx, code)
		if err != nil {
			return nil, err
		}
		var (
			wg     sync.WaitGroup
			inds   []market.Indicator
			policy *market.Indicator
			indErr error
		)
		wg.Add(2)
		go func() {
			defer wg.Done()
			if code == "XM" {
				return // World Bank has no euro-area country series
			}
			inds, indErr = s.mergedIndicators(ctx, code)
		}()
		go func() {
			defer wg.Done()
			policy, _ = chain(ctx, s, "policyrate", s.policy, func(ctx context.Context, p market.PolicyRateProvider) (*market.Indicator, error) {
				return p.PolicyRate(ctx, policyCode(code))
			})
		}()
		wg.Wait()
		if indErr != nil && policy == nil {
			return nil, indErr
		}
		if policy != nil && len(policy.Points) > 0 {
			inds = append(inds, *policy)
		}
		// Display order follows market.Indicators.
		order := map[string]int{}
		for i, m := range market.Indicators {
			order[m.ID] = i
		}
		inds = slices.DeleteFunc(inds, func(x market.Indicator) bool { return len(x.Points) == 0 })
		sort.SliceStable(inds, func(i, j int) bool { return order[inds[i].ID] < order[inds[j].ID] })
		return &market.CountryEconomy{Country: c, Indicators: inds, FetchedAt: time.Now().UTC()}, nil
	})
}

// euroArea members report their policy rate under "XM" at the BIS.
var euroArea = map[string]bool{
	"AT": true, "BE": true, "HR": true, "CY": true, "EE": true, "FI": true, "FR": true, "DE": true,
	"GR": true, "IE": true, "IT": true, "LV": true, "LT": true, "LU": true, "MT": true, "NL": true,
	"PT": true, "SK": true, "SI": true, "ES": true,
}

func policyCode(code string) string {
	if euroArea[code] {
		return "XM"
	}
	return code
}

// worldIndicators are the columns of the world-economies table.
var worldIndicators = []string{
	market.IndGDP, market.IndGDPGrowth, market.IndGDPPerCapita, market.IndInflation,
	market.IndUnemployment, market.IndDebt, market.IndCurrentAccount, market.IndPopulation,
	// map layers (people & security)
	market.IndLifeExpectancy, market.IndInternet, market.IndUrban, market.IndMilitaryGDP, market.IndHomicide,
	// governance indices (Our World in Data)
	market.IndDemocracy, market.IndPressFreedom, market.IndCorruption, market.IndHDI, market.IndRegime,
}

// WorldEconomies is a table of every country's latest headline numbers.
// One upstream call per indicator (all countries at once), fetched in parallel.
func (s *Service) WorldEconomies(ctx context.Context) (*market.WorldEconomies, error) {
	w, err := cache.Get(ctx, s.c, "world", pEconomy, s.loadWorld)
	if err == nil && w.Partial {
		// Re-cache incomplete tables briefly so missing columns are retried soon.
		cache.Set(s.c, "world", pPartial, w)
	}
	return w, err
}

var pPartial = cache.Policy{Fresh: 5 * time.Minute, Stale: time.Hour}

func (s *Service) loadWorld(ctx context.Context) (*market.WorldEconomies, error) {
	cs, err := s.Countries(ctx)
	if err != nil {
		return nil, err
	}
	var (
		mu     sync.Mutex
		wg     sync.WaitGroup
		latest = map[string]map[string]market.LatestValue{} // indicator → country → value
	)
	for _, id := range worldIndicators {
		wg.Add(1)
		go func() {
			defer wg.Done()
			m, err := chain(ctx, s, "economy-latest", s.indicators, func(ctx context.Context, p market.IndicatorProvider) (map[string]market.LatestValue, error) {
				return p.Latest(ctx, id)
			})
			if err == nil {
				mu.Lock()
				latest[id] = m
				mu.Unlock()
			}
		}()
	}
	wg.Add(1)
	var policy map[string]market.LatestValue
	go func() {
		defer wg.Done()
		policy, _ = chain(ctx, s, "policyrates", s.policy, func(ctx context.Context, p market.PolicyRateProvider) (map[string]market.LatestValue, error) {
			return p.PolicyRates(ctx)
		})
	}()
	wg.Wait()
	// The bulk World Bank queries are slow and occasionally time out under
	// parallel load; retry missing columns once, one at a time.
	for _, id := range worldIndicators {
		if _, ok := latest[id]; ok || ctx.Err() != nil {
			continue
		}
		m, err := chain(ctx, s, "economy-latest", s.indicators, func(ctx context.Context, p market.IndicatorProvider) (map[string]market.LatestValue, error) {
			return p.Latest(ctx, id)
		})
		if err == nil {
			latest[id] = m
		}
	}
	if len(latest) == 0 && len(policy) == 0 {
		return nil, errors.New("world economies: no data from any source")
	}

	out := &market.WorldEconomies{Partial: len(latest) < len(worldIndicators) || policy == nil, FetchedAt: time.Now().UTC()}
	for _, m := range market.Indicators {
		if m.ID == market.IndPolicyRate || slices.Contains(worldIndicators, m.ID) {
			out.Indicators = append(out.Indicators, m)
		}
	}
	for _, c := range cs {
		row := market.EconomyRow{Country: c, Values: map[string]market.LatestValue{}}
		for id, byCountry := range latest {
			if v, ok := byCountry[c.Code]; ok {
				row.Values[id] = v
			}
		}
		if v, ok := policy[policyCode(c.Code)]; ok {
			row.Values[market.IndPolicyRate] = v
		}
		if len(row.Values) > 0 {
			out.Rows = append(out.Rows, row)
		}
	}
	return out, nil
}

// Currencies lists fiat currencies by code.
func (s *Service) Currencies() []market.Currency {
	out := make([]market.Currency, 0, len(market.FiatCurrencies))
	for code, name := range market.FiatCurrencies {
		out = append(out, market.Currency{Code: code, Name: name})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Code < out[j].Code })
	return out
}

// Warm pre-loads slow, rarely-changing data (World Bank is 1–12s per call)
// so the first person to open WE or CTRY doesn't wait for it.
func (s *Service) Warm(ctx context.Context) {
	// Live map data and the sanctions list load in parallel with the economy warm-up.
	go func() { _, _ = s.Events(ctx, time.Now().Add(-eventWindow), nil) }()
	go func() { _, _ = s.sanctionsIndex(ctx) }()
	go func() { _, _ = s.Advisories(ctx) }()
	if _, err := s.WorldEconomies(ctx); err != nil {
		return
	}
	for _, code := range []string{"US", "XM", "BR", "CN", "JP", "DE", "GB", "IN"} {
		if ctx.Err() != nil {
			return
		}
		_, _ = s.CountryEconomy(ctx, code)
	}
}

// mergedIndicators asks every indicator source (World Bank, Our World in Data…)
// for the country's series and merges them; the first source wins on a
// duplicate id. Fails only if every source fails.
func (s *Service) mergedIndicators(ctx context.Context, code string) ([]market.Indicator, error) {
	type res struct {
		inds []market.Indicator
		err  error
	}
	results := make([]res, len(s.indicators))
	var wg sync.WaitGroup
	for i, p := range s.indicators {
		wg.Add(1)
		go func() {
			defer wg.Done()
			start := time.Now()
			inds, err := p.CountryIndicators(ctx, code)
			s.health.record(p.Name(), time.Since(start), err)
			results[i] = res{inds, err}
		}()
	}
	wg.Wait()
	seen := map[string]bool{}
	var out []market.Indicator
	var lastErr error
	ok := false
	for _, r := range results {
		if r.err != nil {
			lastErr = r.err
			continue
		}
		ok = true
		for _, ind := range r.inds {
			if !seen[ind.ID] {
				seen[ind.ID] = true
				out = append(out, ind)
			}
		}
	}
	if !ok && lastErr != nil {
		return nil, lastErr
	}
	return out, nil
}

// extraEconomies are added to the World Bank country list.
var extraEconomies = []market.Country{
	{Code: "TW", ISO3: "TWN", Name: "Taiwan", Region: "East Asia & Pacific", Income: "High income", Capital: "Taipei"},
}
