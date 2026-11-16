// Package worldbank adapts the World Bank Indicators API (keyless) to
// market.EconomyProvider.
package worldbank

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

const defaultBase = "https://api.worldbank.org/v2"

// Provider implements market.EconomyProvider.
type Provider struct {
	hc   *httpx.Client
	base string

	countryMu sync.Mutex
	country   map[string]bool // ISO2 → present

	dsMu   sync.Mutex
	ds     map[string]*dataset    // indicator id → history for all countries
	dsLoad map[string]*sync.Mutex // per-indicator download lock
}

func New(hc *httpx.Client) *Provider { return &Provider{hc: hc, base: defaultBase} }

func (p *Provider) Name() string { return "worldbank" }

var _ market.EconomyProvider = (*Provider)(nil)

// indicatorCodes maps MoneyBloom indicator ids to World Bank series codes.
// policy_rate is deliberately absent: it comes from the BIS, not World Bank.
var indicatorCodes = map[string]string{
	market.IndGDP:            "NY.GDP.MKTP.CD",
	market.IndGDPGrowth:      "NY.GDP.MKTP.KD.ZG",
	market.IndGDPPerCapita:   "NY.GDP.PCAP.CD",
	market.IndInflation:      "FP.CPI.TOTL.ZG",
	market.IndUnemployment:   "SL.UEM.TOTL.ZS",
	market.IndDebt:           "GC.DOD.TOTL.GD.ZS",
	market.IndCurrentAccount: "BN.CAB.XOKA.GD.ZS",
	market.IndExports:        "NE.EXP.GNFS.ZS",
	market.IndReserves:       "FI.RES.TOTL.CD",
	market.IndPopulation:     "SP.POP.TOTL",

	market.IndLifeExpectancy: "SP.DYN.LE00.IN",
	market.IndUrban:          "SP.URB.TOTL.IN.ZS",
	market.IndInternet:       "IT.NET.USER.ZS",
	market.IndElectricity:    "EG.ELC.ACCS.ZS",
	market.IndGini:           "SI.POV.GINI",
	market.IndDensity:        "EN.POP.DNST",
	market.IndLandArea:       "AG.LND.TOTL.K2",
	market.IndMilitaryGDP:    "MS.MIL.XPND.GD.ZS",
	market.IndArmedForces:    "MS.MIL.TOTL.P1",
	market.IndHomicide:       "VC.IHR.PSRC.P5",
}

type wbMeta struct {
	Page  int `json:"page"`
	Pages int `json:"pages"`
	Total int `json:"total"`
}

type wbCountry struct {
	ID          string `json:"id"`       // ISO3
	ISO2Code    string `json:"iso2Code"` // ISO2
	Name        string `json:"name"`
	Region      wbLbl  `json:"region"`
	IncomeLevel wbLbl  `json:"incomeLevel"`
	CapitalCity string `json:"capitalCity"`
}

type wbLbl struct {
	ID    string `json:"id"`
	Value string `json:"value"`
}

type wbRow struct {
	Indicator struct {
		ID    string `json:"id"`
		Value string `json:"value"`
	} `json:"indicator"`
	Country struct {
		ID    string `json:"id"`
		Value string `json:"value"`
	} `json:"country"`
	CountryISO3 string   `json:"countryiso3code"`
	Date        string   `json:"date"`
	Value       *float64 `json:"value"`
	Decimal     int      `json:"decimal"`
}

// fetch returns the data rows (second element) of a World Bank 2-element
// response. A single-element [{"message":…}] payload is an unknown-input
// error and maps to ErrNotFound.
func (p *Provider) fetch(ctx context.Context, u string) ([]byte, wbMeta, error) {
	var arr []json.RawMessage
	if err := p.hc.GetJSON(ctx, httpx.Request{URL: u}, &arr); err != nil {
		return nil, wbMeta{}, err
	}
	if len(arr) < 2 {
		return nil, wbMeta{}, market.ErrNotFound
	}
	var meta wbMeta
	if err := json.Unmarshal(arr[0], &meta); err != nil {
		return nil, wbMeta{}, market.ErrNotFound
	}
	return arr[1], meta, nil
}

// Countries lists real countries, dropping World Bank regional aggregates.
func (p *Provider) Countries(ctx context.Context) ([]market.Country, error) {
	u := fmt.Sprintf("%s/country?format=json&per_page=400", p.base)
	body, _, err := p.fetch(ctx, u)
	if err != nil {
		return nil, err
	}
	var rows []wbCountry
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("decode countries: %w", err)
	}
	out := make([]market.Country, 0, len(rows))
	for _, c := range rows {
		if strings.TrimSpace(c.Region.Value) == "Aggregates" {
			continue
		}
		out = append(out, market.Country{
			Code:    c.ISO2Code,
			ISO3:    c.ID,
			Name:    c.Name,
			Region:  strings.TrimSpace(c.Region.Value),
			Income:  strings.TrimSpace(c.IncomeLevel.Value),
			Capital: c.CapitalCity,
		})
	}
	return out, nil
}

// The World Bank API is fragile: per-country and date-filtered queries often
// hang or return 502, while the plain bulk query
//   /country/all/indicator/{CODE}?format=json&per_page=20000
// is edge-cached and returns every country's full history in ~1s (≈4 MB).
// So each indicator is downloaded once as a dataset, held in memory and
// refreshed daily; CountryIndicators and Latest are both served from it.
// If a refresh fails, the previous dataset keeps serving.

const datasetTTL = 24 * time.Hour

type dataset struct {
	byCountry map[string][]market.MacroPoint // ISO2 → ascending, non-null
	fetched   time.Time
}

// dataset returns the in-memory history for one indicator id.
func (p *Provider) dataset(ctx context.Context, id string) (*dataset, error) {
	wb, ok := indicatorCodes[id]
	if !ok {
		return nil, market.ErrUnsupported
	}
	p.dsMu.Lock()
	if p.ds == nil {
		p.ds = map[string]*dataset{}
		p.dsLoad = map[string]*sync.Mutex{}
	}
	if ds := p.ds[id]; ds != nil && time.Since(ds.fetched) < datasetTTL {
		p.dsMu.Unlock()
		return ds, nil
	}
	load := p.dsLoad[id]
	if load == nil {
		load = &sync.Mutex{}
		p.dsLoad[id] = load
	}
	p.dsMu.Unlock()

	// One download per indicator at a time; later callers reuse its result.
	load.Lock()
	defer load.Unlock()
	p.dsMu.Lock()
	old := p.ds[id]
	p.dsMu.Unlock()
	if old != nil && time.Since(old.fetched) < datasetTTL {
		return old, nil
	}

	rows, err := p.fetchComplete(ctx, wb)
	if err != nil {
		if old != nil {
			return old, nil // serve stale rather than nothing
		}
		return nil, err
	}
	set, _ := p.countrySet(ctx) // nil set → accept any 2-letter code
	by := map[string][]market.MacroPoint{}
	for _, r := range rows {
		code := r.Country.ID
		if r.Value == nil || len(code) != 2 || (set != nil && !set[code]) {
			continue
		}
		by[code] = append(by[code], market.MacroPoint{Date: r.Date, Value: *r.Value})
	}
	for _, pts := range by {
		sort.Slice(pts, func(i, j int) bool { return pts[i].Date < pts[j].Date })
	}
	ds := &dataset{byCountry: by, fetched: time.Now()}
	p.dsMu.Lock()
	p.ds[id] = ds
	p.dsMu.Unlock()
	return ds, nil
}

// CountryIndicators returns full history for every supported indicator for
// one ISO2 code, served from the per-indicator datasets. Unknown country →
// ErrNotFound; an error is returned only if no dataset could be loaded.
func (p *Provider) CountryIndicators(ctx context.Context, code string) ([]market.Indicator, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if set, err := p.countrySet(ctx); err == nil && !set[code] {
		return nil, market.ErrNotFound
	}

	var ids []string
	for _, m := range market.Indicators {
		if _, ok := indicatorCodes[m.ID]; ok {
			ids = append(ids, m.ID)
		}
	}
	type res struct {
		ds  *dataset
		err error
	}
	results := make([]res, len(ids))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			ds, err := p.dataset(ctx, id)
			results[i] = res{ds, err}
		}()
	}
	wg.Wait()

	var out []market.Indicator
	var lastErr error
	loaded := 0
	for i, id := range ids {
		if results[i].err != nil {
			lastErr = results[i].err
			continue
		}
		loaded++
		pts := results[i].ds.byCountry[code]
		if len(pts) == 0 {
			continue
		}
		meta, _ := market.IndicatorByID(id)
		out = append(out, market.Indicator{
			IndicatorMeta: meta,
			Points:        append([]market.MacroPoint(nil), pts...),
			Source:        p.Name(),
		})
	}
	if loaded == 0 && lastErr != nil {
		return nil, fmt.Errorf("worldbank: %s: %w", code, lastErr)
	}
	return out, nil
}

// Latest returns the most recent non-empty value per country for one indicator.
func (p *Provider) Latest(ctx context.Context, indicatorID string) (map[string]market.LatestValue, error) {
	ds, err := p.dataset(ctx, indicatorID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]market.LatestValue, len(ds.byCountry))
	for code, pts := range ds.byCountry {
		last := pts[len(pts)-1]
		out[code] = market.LatestValue{Value: last.Value, Date: last.Date}
	}
	return out, nil
}

// bulkVariants are equivalent "whole history, all countries" queries. The
// World Bank edge cache serves some of them truncated (e.g. only the last 4
// years) or hangs on others, and which one is healthy changes over time — so
// try them in order and keep the first complete answer (or the best one).
var bulkVariants = []string{
	"format=json&per_page=25000",
	"format=json&per_page=20000&date=1960:2030",
	"format=json&per_page=20000",
	"format=json&per_page=30000",
}

// minYears: an all-country annual series covering fewer distinct years than
// this is a truncated cache entry, not the real history.
const minYears = 10

func (p *Provider) fetchComplete(ctx context.Context, wbCode string) ([]wbRow, error) {
	var best []wbRow
	bestYears := -1
	var lastErr error
	for _, q := range bulkVariants {
		if ctx.Err() != nil {
			break
		}
		vctx, cancel := context.WithTimeout(ctx, 15*time.Second)
		rows, err := p.fetchAll(vctx, fmt.Sprintf("%s/country/all/indicator/%s?%s", p.base, wbCode, q))
		cancel()
		if err != nil {
			lastErr = err
			continue
		}
		years := map[string]bool{}
		for _, r := range rows {
			if r.Value != nil {
				years[r.Date] = true
			}
		}
		if len(years) > bestYears {
			best, bestYears = rows, len(years)
		}
		if len(years) >= minYears {
			return rows, nil
		}
	}
	if best != nil {
		return best, nil // incomplete, but better than nothing
	}
	return nil, lastErr
}

// fetchAll walks every page of a data endpoint.
func (p *Provider) fetchAll(ctx context.Context, baseURL string) ([]wbRow, error) {
	var all []wbRow
	for page := 1; ; page++ {
		// Only add "page" from page 2 on: the World Bank serves the plain URL
		// from its cache in ~0.1s, but "&page=1" bypasses that cache and can
		// hang for over a minute.
		u := baseURL
		if page > 1 {
			u = fmt.Sprintf("%s&page=%d", baseURL, page)
		}
		body, meta, err := p.fetch(ctx, u)
		if err != nil {
			return nil, err
		}
		var rows []wbRow
		if err := json.Unmarshal(body, &rows); err != nil {
			return nil, fmt.Errorf("decode rows: %w", err)
		}
		all = append(all, rows...)
		if page >= meta.Pages {
			break
		}
	}
	return all, nil
}

// countrySet returns a lazily built, in-process cached set of real ISO2 codes,
// retrying on failure.
func (p *Provider) countrySet(ctx context.Context) (map[string]bool, error) {
	p.countryMu.Lock()
	defer p.countryMu.Unlock()
	if p.country != nil {
		return p.country, nil
	}
	cs, err := p.Countries(ctx)
	if err != nil {
		return nil, err
	}
	m := make(map[string]bool, len(cs))
	for _, c := range cs {
		m[c.Code] = true
	}
	p.country = m
	return m, nil
}
