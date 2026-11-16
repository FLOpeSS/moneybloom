// Package frankfurter adapts the Frankfurter ECB reference-rate API (keyless)
// to the market capability interfaces.
package frankfurter

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

const defaultBase = "https://api.frankfurter.dev/v1"

// supported are the 30 ECB reference currencies frankfurter serves. Pairs with
// an unsupported leg are omitted (currencyapi serves the exotic pairs).
var supported = map[string]bool{
	"AUD": true, "BRL": true, "CAD": true, "CHF": true, "CNY": true, "CZK": true,
	"DKK": true, "EUR": true, "GBP": true, "HKD": true, "HUF": true, "IDR": true,
	"ILS": true, "INR": true, "ISK": true, "JPY": true, "KRW": true, "MXN": true,
	"MYR": true, "NOK": true, "NZD": true, "PHP": true, "PLN": true, "RON": true,
	"SEK": true, "SGD": true, "THB": true, "TRY": true, "USD": true, "ZAR": true,
}

// Provider implements market.FXProvider, market.QuoteProvider and
// market.ChartProvider for FX pairs.
type Provider struct {
	hc   *httpx.Client
	base string
}

func New(hc *httpx.Client) *Provider {
	return &Provider{hc: hc, base: defaultBase}
}

func (p *Provider) Name() string { return "frankfurter" }

var (
	_ market.FXProvider    = (*Provider)(nil)
	_ market.QuoteProvider = (*Provider)(nil)
	_ market.ChartProvider = (*Provider)(nil)
)

func (p *Provider) supports(code string) bool { return supported[code] }

// Rates returns the latest ECB reference rates for base, plus the previous
// business day's rates (for change calculation). The two upstream calls run
// concurrently.
func (p *Provider) Rates(ctx context.Context, base string) (*market.FXRates, error) {
	base = strings.ToUpper(strings.TrimSpace(base))
	if base == "" {
		base = "USD"
	}

	var (
		latest    latestResp
		latestErr error
		hist      histResp
		histErr   error
	)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		u := p.base + "/latest?base=" + url.QueryEscape(base)
		latestErr = p.hc.GetJSON(ctx, httpx.Request{URL: u}, &latest)
	}()
	go func() {
		defer wg.Done()
		end := time.Now()
		start := end.AddDate(0, 0, -7)
		u := fmt.Sprintf("%s/%s..%s?base=%s",
			p.base, start.Format("2006-01-02"), end.Format("2006-01-02"), url.QueryEscape(base))
		histErr = p.hc.GetJSON(ctx, httpx.Request{URL: u}, &hist)
	}()
	wg.Wait()

	if latestErr != nil {
		return nil, latestErr
	}
	out := &market.FXRates{
		Base:   latest.Base,
		Date:   latest.Date,
		Rates:  latest.Rates,
		Source: p.Name(),
	}
	if histErr == nil {
		out.Prev = prevRates(hist.Rates, latest.Date)
	}
	return out, nil
}

// Quotes returns quotes for the FX pairs frankfurter covers; other symbols are
// omitted so later providers (currencyapi) can serve them.
func (p *Provider) Quotes(ctx context.Context, symbols []string) ([]market.Quote, error) {
	type pair struct{ base, quote string }
	var pairs []pair
	baseSet := map[string]map[string]bool{} // base → set of quote currencies
	seen := map[string]bool{}
	for _, sym := range symbols {
		b, q, ok := market.ParseFXPair(sym)
		if !ok || !p.supports(b) || !p.supports(q) {
			continue
		}
		canon := market.FXSymbol(b, q)
		if seen[canon] {
			continue
		}
		seen[canon] = true
		pairs = append(pairs, pair{b, q})
		if baseSet[b] == nil {
			baseSet[b] = map[string]bool{}
		}
		baseSet[b][q] = true
	}
	if len(pairs) == 0 {
		return nil, nil
	}

	type baseResult struct {
		latest latestResp
		prev   map[string]float64
		err    error
	}
	results := make(map[string]baseResult, len(baseSet))
	var mu sync.Mutex
	var wg sync.WaitGroup
	for b, qs := range baseSet {
		b, qs := b, qs
		wg.Add(1)
		go func() {
			defer wg.Done()
			quotes := make([]string, 0, len(qs))
			for q := range qs {
				quotes = append(quotes, q)
			}
			sort.Strings(quotes)
			latest, prev, err := p.pairRates(ctx, b, quotes)
			mu.Lock()
			results[b] = baseResult{latest, prev, err}
			mu.Unlock()
		}()
	}
	wg.Wait()

	out := make([]market.Quote, 0, len(pairs))
	for _, pr := range pairs {
		res, ok := results[pr.base]
		if !ok || res.err != nil {
			continue
		}
		rate, has := res.latest.Rates[pr.quote]
		if !has {
			continue
		}
		out = append(out, p.fxQuote(pr.base, pr.quote, rate, res.prev[pr.quote], res.latest.Date))
	}
	return out, nil
}

// pairRates fetches the latest and previous-business-day rates for one base
// restricted to the given quote currencies.
func (p *Provider) pairRates(ctx context.Context, base string, quotes []string) (latestResp, map[string]float64, error) {
	syms := strings.Join(quotes, ",")
	var (
		latest    latestResp
		latestErr error
		hist      histResp
		histErr   error
	)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		u := p.base + "/latest?base=" + url.QueryEscape(base) + "&symbols=" + url.QueryEscape(syms)
		latestErr = p.hc.GetJSON(ctx, httpx.Request{URL: u}, &latest)
	}()
	go func() {
		defer wg.Done()
		end := time.Now()
		start := end.AddDate(0, 0, -7)
		u := fmt.Sprintf("%s/%s..%s?base=%s&symbols=%s",
			p.base, start.Format("2006-01-02"), end.Format("2006-01-02"),
			url.QueryEscape(base), url.QueryEscape(syms))
		histErr = p.hc.GetJSON(ctx, httpx.Request{URL: u}, &hist)
	}()
	wg.Wait()

	if latestErr != nil {
		return latestResp{}, nil, latestErr
	}
	var prev map[string]float64
	if histErr == nil {
		prev = prevRates(hist.Rates, latest.Date)
	}
	return latest, prev, nil
}

// Chart returns a price series for an FX pair. Unsupported currency →
// ErrNotFound (falls through to currencyapi); non-FX symbol → ErrUnsupported.
func (p *Provider) Chart(ctx context.Context, symbol string, r market.Range) (*market.Chart, error) {
	b, q, ok := market.ParseFXPair(symbol)
	if !ok {
		return nil, market.ErrUnsupported
	}
	if !p.supports(b) || !p.supports(q) {
		return nil, market.ErrNotFound
	}

	start, interval, weekly := frankRange(r)
	end := time.Now().UTC()
	u := fmt.Sprintf("%s/%s..%s?base=%s&symbols=%s",
		p.base, start.Format("2006-01-02"), end.Format("2006-01-02"),
		url.QueryEscape(b), url.QueryEscape(q))
	var hist histResp
	if err := p.hc.GetJSON(ctx, httpx.Request{URL: u}, &hist); err != nil {
		return nil, err
	}

	dates := make([]string, 0, len(hist.Rates))
	for d := range hist.Rates {
		dates = append(dates, d)
	}
	sort.Strings(dates)
	daily := make([]market.Candle, 0, len(dates))
	for _, d := range dates {
		rate, ok := hist.Rates[d][q]
		if !ok {
			continue
		}
		t, err := time.Parse("2006-01-02", d)
		if err != nil {
			continue
		}
		daily = append(daily, market.Candle{Time: t.UTC().Unix(), Open: rate, High: rate, Low: rate, Close: rate})
	}
	if len(daily) == 0 {
		return nil, market.ErrNotFound
	}
	candles := daily
	if weekly {
		candles = aggregateWeekly(daily)
	}
	return &market.Chart{
		Symbol:   market.FXSymbol(b, q),
		Range:    r,
		Interval: interval,
		Candles:  candles,
		Source:   p.Name(),
	}, nil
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

// fxName renders "US Dollar / Brazilian Real".
func fxName(base, quote string) string {
	return market.FiatCurrencies[base] + " / " + market.FiatCurrencies[quote]
}

// fixingTime is the ECB reference-rate publication time (16:00 CET → 15:00 UTC).
func fixingTime(date string) time.Time {
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return time.Time{}
	}
	return t.Add(15 * time.Hour).UTC()
}

// frankRange maps a chart range to the series window and aggregation.
func frankRange(r market.Range) (start time.Time, interval string, weekly bool) {
	now := time.Now().UTC()
	switch r {
	case market.Range1D, market.Range5D:
		return now.AddDate(0, 0, -10), "1d", false
	case market.Range1M:
		return now.AddDate(0, -1, 0), "1d", false
	case market.Range6M:
		return now.AddDate(0, -6, 0), "1wk", true
	case market.RangeYTD:
		return time.Date(now.Year(), 1, 1, 0, 0, 0, 0, time.UTC), "1wk", true
	case market.Range1Y:
		return now.AddDate(-1, 0, 0), "1wk", true
	case market.Range5Y:
		return now.AddDate(-5, 0, 0), "1wk", true
	case market.RangeMax:
		return time.Date(1999, 1, 4, 0, 0, 0, 0, time.UTC), "1wk", true
	}
	return now.AddDate(0, 0, -10), "1d", false
}

// aggregateWeekly folds ascending daily candles into Monday-anchored weekly bars.
func aggregateWeekly(daily []market.Candle) []market.Candle {
	var out []market.Candle
	var cur *market.Candle
	var curKey string
	for _, c := range daily {
		t := time.Unix(c.Time, 0).UTC()
		wd := (int(t.Weekday()) + 6) % 7 // Monday == 0
		monday := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -wd)
		key := monday.Format("2006-01-02")
		if cur == nil || key != curKey {
			if cur != nil {
				out = append(out, *cur)
			}
			nc := c
			cur = &nc
			curKey = key
			continue
		}
		if c.High > cur.High {
			cur.High = c.High
		}
		if c.Low < cur.Low {
			cur.Low = c.Low
		}
		cur.Close = c.Close
	}
	if cur != nil {
		out = append(out, *cur)
	}
	return out
}

// prevRates picks the rates for the business day immediately before date.
func prevRates(byDate map[string]map[string]float64, date string) map[string]float64 {
	keys := make([]string, 0, len(byDate))
	for k := range byDate {
		if k < date {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return nil
	}
	sort.Strings(keys)
	return byDate[keys[len(keys)-1]]
}

type latestResp struct {
	Base  string             `json:"base"`
	Date  string             `json:"date"`
	Rates map[string]float64 `json:"rates"`
}

type histResp struct {
	Rates map[string]map[string]float64 `json:"rates"`
}
