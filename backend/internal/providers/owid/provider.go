// Package owid adapts Our World in Data grapher CSVs (keyless; republishes
// V-Dem, RSF, TI, UNDP) to market.IndicatorProvider.
package owid

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

const defaultBase = "https://ourworldindata.org/grapher"

// Provider implements market.IndicatorProvider.
type Provider struct {
	hc   *httpx.Client
	base string

	dsMu   sync.Mutex
	ds     map[string]*dataset
	dsLoad map[string]*sync.Mutex
}

func New(hc *httpx.Client) *Provider { return &Provider{hc: hc, base: defaultBase} }

func (p *Provider) Name() string { return "owid" }

var _ market.IndicatorProvider = (*Provider)(nil)

// indicatorSpec maps a MoneyBloom indicator id to its OWID grapher slug and
// the value column in the full (short-name) CSV. A non-nil mapVal converts
// the raw cell (used for OWID's categorical regime rows) before parsing.
type indicatorSpec struct {
	slug   string
	column string
	mapVal func(string) (float64, bool)
}

var indicatorSpecs = map[string]indicatorSpec{
	market.IndDemocracy:    {slug: "electoral-democracy-index", column: "electdem_vdem__estimate_best"},
	market.IndPressFreedom: {slug: "press-freedom-index-rsf", column: "press_freedom_score"},
	market.IndCorruption:   {slug: "ti-corruption-perception-index", column: "cpi_score"},
	market.IndHDI:          {slug: "human-development-index", column: "hdi__sex_total"},
	market.IndRegime:       {slug: "political-regime", column: "regime_row_owid", mapVal: regimeValue},
}

// regimeValue maps OWID's categorical regime label to the V-Dem ordinal scale
// (0 closed autocracy, 1 electoral autocracy, 2 electoral democracy,
// 3 liberal democracy).
func regimeValue(s string) (float64, bool) {
	switch strings.TrimSpace(s) {
	case "Closed autocracy":
		return 0, true
	case "Electoral autocracy":
		return 1, true
	case "Electoral democracy":
		return 2, true
	case "Liberal democracy":
		return 3, true
	}
	return 0, false
}

const datasetTTL = 24 * time.Hour

type dataset struct {
	byCountry map[string][]market.MacroPoint // ISO2 → ascending, non-null
	fetched   time.Time
}

// dataset returns the in-memory history for one indicator id, downloaded once
// and refreshed daily. A failed refresh keeps serving the previous dataset.
// One download per id at a time.
func (p *Provider) dataset(ctx context.Context, id string) (*dataset, error) {
	spec, ok := indicatorSpecs[id]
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

	load.Lock()
	defer load.Unlock()
	p.dsMu.Lock()
	old := p.ds[id]
	p.dsMu.Unlock()
	if old != nil && time.Since(old.fetched) < datasetTTL {
		return old, nil
	}

	by, err := p.download(ctx, spec)
	if err != nil {
		if old != nil {
			return old, nil // serve stale rather than nothing
		}
		return nil, err
	}
	ds := &dataset{byCountry: by, fetched: time.Now()}
	p.dsMu.Lock()
	p.ds[id] = ds
	p.dsMu.Unlock()
	return ds, nil
}

func (p *Provider) download(ctx context.Context, spec indicatorSpec) (map[string][]market.MacroPoint, error) {
	u := fmt.Sprintf("%s/%s.csv?v=1&csvType=full&useColumnShortNames=true", p.base, spec.slug)
	body, err := p.hc.Get(ctx, httpx.Request{URL: u})
	if err != nil {
		return nil, fmt.Errorf("owid: %s: %w", spec.slug, err)
	}
	return parseCSV(body, spec)
}

// parseCSV parses an OWID grapher CSV with header
// "entity,code,year,<value column>[,owid_region]" into ISO2-keyed series.
// Aggregates (codes prefixed "OWID_" or empty) and years before 1950 are
// dropped; the ISO3 code is mapped to ISO2 via market.ISO3ToISO2.
func parseCSV(body []byte, spec indicatorSpec) (map[string][]market.MacroPoint, error) {
	r := csv.NewReader(bytes.NewReader(body))
	r.FieldsPerRecord = -1 // the owid_region column is optional
	header, err := r.Read()
	if err != nil {
		return nil, fmt.Errorf("owid %s: read header: %w", spec.slug, err)
	}
	idx := map[string]int{}
	for i, h := range header {
		idx[strings.TrimSpace(h)] = i
	}
	codeIdx, okC := idx["code"]
	yearIdx, okY := idx["year"]
	valIdx, okV := idx[spec.column]
	if !okC || !okY || !okV {
		return nil, fmt.Errorf("owid %s: expected columns code,year,%s in header %v", spec.slug, spec.column, header)
	}

	by := map[string][]market.MacroPoint{}
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("owid %s: read record: %w", spec.slug, err)
		}
		if len(rec) <= valIdx {
			continue
		}
		code := strings.TrimSpace(rec[codeIdx])
		if code == "" || strings.HasPrefix(code, "OWID_") {
			continue
		}
		iso2, ok := market.ISO3ToISO2[code]
		if !ok {
			continue
		}
		yearStr := strings.TrimSpace(rec[yearIdx])
		year, err := strconv.ParseFloat(yearStr, 64)
		if err != nil || year < 1950 {
			continue
		}
		var v float64
		if spec.mapVal != nil {
			if f, ok := spec.mapVal(rec[valIdx]); ok {
				v = f
			} else {
				continue
			}
		} else {
			f, err := strconv.ParseFloat(strings.TrimSpace(rec[valIdx]), 64)
			if err != nil {
				continue
			}
			v = f
		}
		by[iso2] = append(by[iso2], market.MacroPoint{Date: yearStr, Value: v})
	}
	for _, pts := range by {
		sort.Slice(pts, func(i, j int) bool { return pts[i].Date < pts[j].Date })
	}
	return by, nil
}

// CountryIndicators returns full history for every supported indicator for
// one ISO2 code, served from the per-indicator datasets. Partial failures are
// tolerated; an error is returned only if no dataset could be loaded.
func (p *Provider) CountryIndicators(ctx context.Context, code string) ([]market.Indicator, error) {
	code = strings.ToUpper(strings.TrimSpace(code))

	var ids []string
	for _, m := range market.Indicators {
		if _, ok := indicatorSpecs[m.ID]; ok {
			ids = append(ids, m.ID)
		}
	}
	type res struct {
		ds  *dataset
		err error
	}
	results := make([]res, len(ids))
	var wg sync.WaitGroup
	for i, id := range ids {
		wg.Add(1)
		go func() {
			defer wg.Done()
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
		return nil, fmt.Errorf("owid: %s: %w", code, lastErr)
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
