// Package currencyapi adapts the keyless fawazahmed0 currency-api (150+ fiat
// currencies, daily) to FX capabilities.
package currencyapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

const (
	// primaryBase is the jsDelivr CDN mirror; the version segment ("latest" or
	// a YYYY-MM-DD snapshot) is appended as "@version".
	primaryBase = "https://cdn.jsdelivr.net/npm/@fawazahmed0/currency-api"
	// fallbackBase is the pages.dev mirror; %s is the version segment.
	fallbackBase = "https://%s.currency-api.pages.dev"

	maxInFlight = 8
	// maxStart is the earliest available snapshot date on both mirrors.
	maxStart = "2024-03-02" // earliest snapshot both mirrors serve
)

// Provider implements market.FXProvider, market.QuoteProvider,
// market.ChartProvider and market.SearchProvider for FX pairs.
type Provider struct {
	hc       *httpx.Client
	primary  string // default primaryBase
	fallback string // default fallbackBase (contains %s for the version)
}

func New(hc *httpx.Client) *Provider {
	return &Provider{hc: hc, primary: primaryBase, fallback: fallbackBase}
}

func (p *Provider) Name() string { return "currencyapi" }

var (
	_ market.FXProvider     = (*Provider)(nil)
	_ market.QuoteProvider  = (*Provider)(nil)
	_ market.ChartProvider  = (*Provider)(nil)
	_ market.SearchProvider = (*Provider)(nil)
)

// url builds a snapshot URL. fb selects the fallback mirror.
func (p *Provider) url(ver, baseLower string, fb bool) string {
	if fb {
		return fmt.Sprintf(p.fallback, ver) + "/v1/currencies/" + baseLower + ".json"
	}
	return p.primary + "@" + ver + "/v1/currencies/" + baseLower + ".json"
}

// fetch retrieves one dated snapshot, falling back to the secondary mirror on
// any failure.
func (p *Provider) fetch(ctx context.Context, ver, baseLower string) (snapResp, error) {
	b, err := p.hc.Get(ctx, httpx.Request{URL: p.url(ver, baseLower, false)})
	if err != nil {
		b, err = p.hc.Get(ctx, httpx.Request{URL: p.url(ver, baseLower, true)})
		if err != nil {
			return snapResp{}, err
		}
	}
	var s snapResp
	if err := json.Unmarshal(b, &s); err != nil {
		return snapResp{}, fmt.Errorf("currencyapi: decode: %w", err)
	}
	return s, nil
}

// prevSnap returns the most recent snapshot before today, walking back up to
// 7 days to skip gaps (weekends, missing snapshots).
func (p *Provider) prevSnap(ctx context.Context, baseLower string) (snapResp, error) {
	for i := 1; i <= 7; i++ {
		d := time.Now().UTC().AddDate(0, 0, -i).Format("2006-01-02")
		s, err := p.fetch(ctx, d, baseLower)
		if err == nil {
			return s, nil
		}
		if !errors.Is(err, market.ErrNotFound) {
			return snapResp{}, err
		}
	}
	return snapResp{}, market.ErrNotFound
}

// Rates returns the latest rates for base plus the previous day's snapshot.
func (p *Provider) Rates(ctx context.Context, base string) (*market.FXRates, error) {
	base = strings.ToUpper(strings.TrimSpace(base))
	if base == "" {
		base = "USD"
	}
	lower := strings.ToLower(base)

	var (
		latest    snapResp
		latestErr error
		prev      snapResp
		prevErr   error
	)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		latest, latestErr = p.fetch(ctx, "latest", lower)
	}()
	go func() {
		defer wg.Done()
		prev, prevErr = p.prevSnap(ctx, lower)
	}()
	wg.Wait()

	if latestErr != nil {
		return nil, latestErr
	}
	out := &market.FXRates{
		Base:   base,
		Date:   latest.Date,
		Rates:  fiatOnly(latest),
		Source: p.Name(),
	}
	if prevErr == nil {
		out.Prev = fiatOnly(prev)
	}
	return out, nil
}

// Quotes returns quotes for the FX pairs among the input; other symbols are
// omitted.
func (p *Provider) Quotes(ctx context.Context, symbols []string) ([]market.Quote, error) {
	type pair struct{ base, quote string }
	var pairs []pair
	bases := map[string]bool{}
	seen := map[string]bool{}
	for _, sym := range symbols {
		b, q, ok := market.ParseFXPair(sym)
		if !ok {
			continue
		}
		canon := market.FXSymbol(b, q)
		if seen[canon] {
			continue
		}
		seen[canon] = true
		pairs = append(pairs, pair{b, q})
		bases[b] = true
	}
	if len(pairs) == 0 {
		return nil, nil
	}

	type baseResult struct {
		latest, prev snapResp
		err          error
	}
	results := make(map[string]baseResult, len(bases))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for b := range bases {
		b := b
		wg.Add(1)
		go func() {
			defer wg.Done()
			var latest, prev snapResp
			var latestErr, prevErr error
			var w2 sync.WaitGroup
			w2.Add(2)
			go func() { defer w2.Done(); latest, latestErr = p.fetch(ctx, "latest", strings.ToLower(b)) }()
			go func() { defer w2.Done(); prev, prevErr = p.prevSnap(ctx, strings.ToLower(b)) }()
			w2.Wait()
			var err error
			if latestErr != nil {
				err = latestErr
			} else if prevErr != nil {
				err = prevErr
			}
			mu.Lock()
			results[b] = baseResult{latest, prev, err}
			mu.Unlock()
		}()
	}
	wg.Wait()

	out := make([]market.Quote, 0, len(pairs))
	for _, pr := range pairs {
		res := results[pr.base]
		if res.err != nil {
			continue
		}
		rate, has := fiatOnly(res.latest)[pr.quote]
		if !has {
			continue
		}
		out = append(out, p.fxQuote(pr.base, pr.quote, rate, fiatOnly(res.prev)[pr.quote], res.latest.Date))
	}
	return out, nil
}

// Chart builds a price series by sampling dated snapshots concurrently. Dates
// that 404 are skipped.
func (p *Provider) Chart(ctx context.Context, symbol string, r market.Range) (*market.Chart, error) {
	b, q, ok := market.ParseFXPair(symbol)
	if !ok {
		return nil, market.ErrUnsupported
	}
	lower := strings.ToLower(b)
	dates := sampleDates(r)

	sem := make(chan struct{}, maxInFlight)
	var mu sync.Mutex
	var candles []market.Candle
	var wg sync.WaitGroup
	for _, d := range dates {
		d := d
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			s, err := p.fetch(ctx, d, lower)
			if err != nil {
				return // 404 or transient failure: skip this date
			}
			rate, has := fiatOnly(s)[q]
			if !has || rate == 0 {
				return
			}
			t, err := time.Parse("2006-01-02", d)
			if err != nil {
				return
			}
			mu.Lock()
			candles = append(candles, market.Candle{Time: t.UTC().Unix(), Open: rate, High: rate, Low: rate, Close: rate})
			mu.Unlock()
		}()
	}
	wg.Wait()
	if len(candles) == 0 {
		return nil, market.ErrNotFound
	}
	sort.Slice(candles, func(i, j int) bool { return candles[i].Time < candles[j].Time })
	return &market.Chart{
		Symbol:   market.FXSymbol(b, q),
		Range:    r,
		Interval: intervalFor(r),
		Candles:  candles,
		Source:   p.Name(),
	}, nil
}

// Search matches FX pairs and currencies against the local FiatCurrencies
// table (no network).
func (p *Provider) Search(ctx context.Context, query string, limit int) ([]market.SearchResult, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 20
	}
	norm := strings.NewReplacer("-", "", "/", "", " ", "", "=X", "").Replace(strings.ToUpper(q))

	seen := map[string]bool{}
	var results []market.SearchResult
	add := func(base, quote string) {
		if base == quote || !market.IsFiat(base) || !market.IsFiat(quote) {
			return
		}
		sym := market.FXSymbol(base, quote)
		if seen[sym] {
			return
		}
		seen[sym] = true
		results = append(results, market.SearchResult{
			Symbol:   sym,
			Name:     fxName(base, quote),
			Class:    market.FX,
			Exchange: "FX",
			Source:   p.Name(),
		})
	}

	if b, qq, ok := market.ParseFXPair(norm); ok {
		add(b, qq)
	} else if len(norm) == 3 && market.IsFiat(norm) {
		add("USD", norm)
		if norm != "USD" {
			add(norm, "USD")
		}
		add("EUR", norm)
	} else if len(norm) >= 3 {
		lower := strings.ToLower(norm)
		var codes []string
		for code, name := range market.FiatCurrencies {
			if strings.Contains(strings.ToLower(name), lower) {
				codes = append(codes, code)
			}
		}
		sort.Strings(codes)
		for _, code := range codes {
			if len(seen) >= 6 {
				break
			}
			add("USD", code)
		}
	}

	if len(results) > limit {
		results = results[:limit]
	}
	return results, nil
}

func (p *Provider) fxQuote(base, quote string, rate, prev float64, date string) market.Quote {
	q := market.Quote{
		Symbol:      market.FXSymbol(base, quote),
		Name:        fxName(base, quote),
		Class:       market.FX,
		Price:       rate,
		Currency:    quote,
		MarketState: "closed",
		Time:        fixingTime(date),
		Source:      p.Name(),
	}
	if prev != 0 {
		q.PrevClose = prev
		q.Change = rate - prev
		q.ChangePct = (rate - prev) / prev * 100
	}
	return q
}

func fxName(base, quote string) string {
	return market.FiatCurrencies[base] + " / " + market.FiatCurrencies[quote]
}

func fixingTime(date string) time.Time {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return time.Time{}
	}
	return t.Add(15 * time.Hour).UTC() // reference-rate publication ~16:00 CET
}

// sampleDates returns the snapshot dates to fetch for a range, ascending.
func sampleDates(r market.Range) []string {
	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	var out []string
	switch r {
	case market.Range6M, market.RangeYTD, market.Range1Y:
		var start time.Time
		switch r {
		case market.Range6M:
			start = today.AddDate(0, -6, 0)
		case market.RangeYTD:
			start = time.Date(today.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
		case market.Range1Y:
			start = today.AddDate(-1, 0, 0)
		}
		for d := start; !d.After(today); d = d.AddDate(0, 0, 7) {
			out = append(out, d.Format("2006-01-02"))
		}
	case market.Range5Y:
		out = monthlySamples(today.AddDate(-5, 0, 0), today)
	case market.RangeMax:
		start, _ := time.Parse("2006-01-02", maxStart)
		out = monthlySamples(start, today)
	default: // 1d, 5d, 1m → daily for the last 31 days
		for i := 30; i >= 0; i-- {
			out = append(out, today.AddDate(0, 0, -i).Format("2006-01-02"))
		}
	}
	return out
}

// monthlySamples returns month-start dates from start to end inclusive.
func monthlySamples(start, end time.Time) []string {
	// First sample is start itself (it may be mid-month, e.g. the earliest
	// snapshot); later samples fall on the 1st of each month.
	out := []string{start.Format("2006-01-02")}
	d := time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, 1, 0)
	for !d.After(end) {
		out = append(out, d.Format("2006-01-02"))
		d = d.AddDate(0, 1, 0)
	}
	return out
}

func intervalFor(r market.Range) string {
	switch r {
	case market.Range6M, market.RangeYTD, market.Range1Y:
		return "1wk"
	case market.Range5Y, market.RangeMax:
		return "1mo"
	default:
		return "1d"
	}
}

// snapResp is one dated snapshot: {"date":"2026-11-16","usd":{"brl":5.66,…}}.
type snapResp struct {
	Date  string
	Rates map[string]float64
}

func (s *snapResp) UnmarshalJSON(b []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	s.Rates = map[string]float64{}
	for k, v := range raw {
		if k == "date" {
			_ = json.Unmarshal(v, &s.Date)
			continue
		}
		// The rates object is keyed by the base ("usd"). Do not break early:
		// map order is random and "date" may come later.
		var m map[string]float64
		if err := json.Unmarshal(v, &m); err == nil {
			s.Rates = m
		}
	}
	return nil
}

// fiatOnly upper-cases codes and drops crypto, metals and other non-fiat keys.
func fiatOnly(s snapResp) map[string]float64 {
	out := make(map[string]float64, len(s.Rates))
	for k, v := range s.Rates {
		code := strings.ToUpper(k)
		if market.IsFiat(code) {
			out[code] = v
		}
	}
	return out
}
