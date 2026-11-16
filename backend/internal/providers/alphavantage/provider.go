// Package alphavantage adapts Alpha Vantage (free API key) to the market capability interfaces.
package alphavantage

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

var (
	_ market.ChartProvider = (*Provider)(nil)
	_ market.QuoteProvider = (*Provider)(nil)
)

const (
	defaultBase     = "https://www.alphavantage.co/query"
	maxQuoteSymbols = 5
)

// Provider implements market.ChartProvider and market.QuoteProvider against
// Alpha Vantage. It is a low-rate-limit last resort.
type Provider struct {
	hc     *httpx.Client
	apiKey string
	base   string
}

func New(hc *httpx.Client, apiKey string) *Provider {
	if apiKey == "" {
		return nil
	}
	return &Provider{hc: hc, apiKey: apiKey, base: defaultBase}
}

func (p *Provider) Name() string { return "alphavantage" }

func (p *Provider) url(fn, symbol string, extra url.Values) string {
	q := url.Values{
		"function": {fn},
		"symbol":   {symbol},
		"apikey":   {p.apiKey},
	}
	for k, vs := range extra {
		for _, v := range vs {
			q.Add(k, v)
		}
	}
	return p.base + "?" + q.Encode()
}

// getBody fetches a URL and maps Alpha Vantage's in-band error envelopes to
// the sentinel errors (Note/Information → rate limited, Error Message → not
// found). A successful payload is returned raw for the caller to decode.
func (p *Provider) getBody(ctx context.Context, u string) ([]byte, error) {
	b, err := p.hc.Get(ctx, httpx.Request{URL: u})
	if err != nil {
		return nil, err
	}
	if e, ok := avEnvelope(b); ok {
		return nil, e
	}
	return b, nil
}

func avEnvelope(b []byte) (error, bool) {
	var probe struct {
		Note     string `json:"Note"`
		Info     string `json:"Information"`
		ErrorMsg string `json:"Error Message"`
	}
	if err := json.Unmarshal(b, &probe); err != nil {
		return nil, false
	}
	if probe.Note != "" || probe.Info != "" {
		return market.ErrRateLimited, true
	}
	if probe.ErrorMsg != "" {
		return market.ErrNotFound, true
	}
	return nil, false
}

// --- ChartProvider ---------------------------------------------------------

type dailyPoint struct {
	Open   string `json:"1. open"`
	High   string `json:"2. high"`
	Low    string `json:"3. low"`
	Close  string `json:"4. close"`
	Volume string `json:"5. volume"`
}

type dailyResp struct {
	TimeSeries map[string]dailyPoint `json:"Time Series (Daily)"`
}

func (p *Provider) Chart(ctx context.Context, symbol string, r market.Range) (*market.Chart, error) {
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	if _, _, ok := market.ParseFXPair(symbol); ok {
		return nil, market.ErrUnsupported
	}

	outputsize := "compact"
	interval := "1d"
	weekly := false
	switch r {
	case market.Range1D, market.Range5D:
		return nil, market.ErrUnsupported
	case market.Range1M, market.Range6M, market.RangeYTD:
		outputsize = "compact"
	case market.Range1Y:
		outputsize = "full"
	case market.Range5Y, market.RangeMax:
		outputsize = "full"
		weekly = true
		interval = "1wk"
	default:
		return nil, market.ErrUnsupported
	}

	u := p.url("TIME_SERIES_DAILY", symbol, url.Values{"outputsize": {outputsize}})
	b, err := p.getBody(ctx, u)
	if err != nil {
		return nil, err
	}
	var d dailyResp
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, fmt.Errorf("alphavantage: decode %s: %w", symbol, err)
	}
	if len(d.TimeSeries) == 0 {
		return nil, market.ErrNotFound
	}
	candles := dailyToCandles(d.TimeSeries)
	if weekly {
		candles = aggregateWeekly(candles)
	}
	return &market.Chart{
		Symbol:   symbol,
		Range:    r,
		Interval: interval,
		Candles:  candles,
		Source:   p.Name(),
	}, nil
}

// dailyToCandles converts the date-keyed map into ascending candles.
func dailyToCandles(m map[string]dailyPoint) []market.Candle {
	dates := make([]string, 0, len(m))
	for d := range m {
		dates = append(dates, d)
	}
	sort.Strings(dates)
	out := make([]market.Candle, 0, len(dates))
	for _, d := range dates {
		p := m[d]
		t, err := time.Parse("2006-01-02", d)
		if err != nil {
			continue
		}
		c := market.Candle{
			Time:   t.UTC().Unix(),
			Open:   httpx.NumOr0(p.Open),
			High:   httpx.NumOr0(p.High),
			Low:    httpx.NumOr0(p.Low),
			Close:  httpx.NumOr0(p.Close),
			Volume: httpx.NumOr0(p.Volume),
		}
		out = append(out, c)
	}
	return out
}

// aggregateWeekly groups ascending daily candles into Monday-anchored weekly bars.
func aggregateWeekly(candles []market.Candle) []market.Candle {
	var out []market.Candle
	var cur market.Candle
	var curWeek string
	flush := func() {
		if curWeek != "" {
			out = append(out, cur)
		}
	}
	for _, c := range candles {
		wk := weekKey(time.Unix(c.Time, 0).UTC())
		if wk != curWeek {
			flush()
			cur, curWeek = c, wk
			continue
		}
		if c.High > cur.High {
			cur.High = c.High
		}
		if c.Low < cur.Low {
			cur.Low = c.Low
		}
		cur.Close = c.Close
		cur.Volume += c.Volume
	}
	flush()
	return out
}

func weekKey(t time.Time) string {
	offset := (int(t.Weekday()) + 6) % 7 // Monday == 0
	return t.AddDate(0, 0, -offset).Format("2006-01-02")
}

// --- QuoteProvider ---------------------------------------------------------

type globalQuote struct {
	Symbol        string `json:"01. symbol"`
	Open          string `json:"02. open"`
	High          string `json:"03. high"`
	Low           string `json:"04. low"`
	Price         string `json:"05. price"`
	Volume        string `json:"06. volume"`
	LatestTrading string `json:"07. latest trading day"`
	PrevClose     string `json:"08. previous close"`
	Change        string `json:"09. change"`
	ChangePct     string `json:"10. change percent"`
}

type globalQuoteResp struct {
	GlobalQuote globalQuote `json:"Global Quote"`
}

func (p *Provider) Quotes(ctx context.Context, symbols []string) ([]market.Quote, error) {
	var syms []string
	for _, s := range symbols {
		s = strings.ToUpper(strings.TrimSpace(s))
		if s == "" || strings.Contains(s, "-USD") {
			continue
		}
		if _, _, ok := market.ParseFXPair(s); ok {
			continue
		}
		syms = append(syms, s)
	}
	if len(syms) > maxQuoteSymbols {
		syms = syms[:maxQuoteSymbols]
	}
	var out []market.Quote
	var lastErr error
	for _, s := range syms {
		q, err := p.quote(ctx, s)
		if err != nil {
			lastErr = err
			if err == market.ErrRateLimited {
				break
			}
			continue
		}
		if q != nil {
			out = append(out, *q)
		}
	}
	if len(out) == 0 && lastErr != nil {
		return nil, lastErr
	}
	return out, nil
}

func (p *Provider) quote(ctx context.Context, sym string) (*market.Quote, error) {
	b, err := p.getBody(ctx, p.url("GLOBAL_QUOTE", sym, nil))
	if err != nil {
		return nil, err
	}
	var r globalQuoteResp
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	g := r.GlobalQuote
	if g.Symbol == "" {
		return nil, nil
	}
	var t time.Time
	if g.LatestTrading != "" {
		if parsed, e := time.Parse("2006-01-02", g.LatestTrading); e == nil {
			t = parsed.UTC()
		}
	}
	return &market.Quote{
		Symbol:    strings.ToUpper(g.Symbol),
		Price:     httpx.NumOr0(g.Price),
		Change:    httpx.NumOr0(g.Change),
		ChangePct: httpx.NumOr0(g.ChangePct),
		PrevClose: httpx.NumOr0(g.PrevClose),
		Open:      httpx.NumOr0(g.Open),
		High:      httpx.NumOr0(g.High),
		Low:       httpx.NumOr0(g.Low),
		Volume:    httpx.NumOr0(g.Volume),
		Time:      t,
		Source:    p.Name(),
	}, nil
}
