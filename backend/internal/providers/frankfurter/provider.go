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

// Provider implements market.FXProvider.
type Provider struct {
	hc   *httpx.Client
	base string
}

func New(hc *httpx.Client) *Provider {
	return &Provider{hc: hc, base: defaultBase}
}

func (p *Provider) Name() string { return "frankfurter" }

var _ market.FXProvider = (*Provider)(nil)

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
