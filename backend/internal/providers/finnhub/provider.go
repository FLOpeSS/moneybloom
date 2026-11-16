// Package finnhub adapts Finnhub (free API key) to the market capability interfaces.
package finnhub

import (
	"context"
	"fmt"
	"hash/fnv"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

var (
	_ market.QuoteProvider    = (*Provider)(nil)
	_ market.NewsProvider     = (*Provider)(nil)
	_ market.ProfileProvider  = (*Provider)(nil)
	_ market.SearchProvider   = (*Provider)(nil)
	_ market.CalendarProvider = (*Provider)(nil)
)

const (
	defaultBase      = "https://finnhub.io/api/v1"
	maxQuoteInFlight = 8
)

// Provider implements several market capability interfaces against Finnhub.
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

func (p *Provider) Name() string { return "finnhub" }

// getJSON fetches a full URL and decodes it, wrapping auth failures so the
// caller knows the key was rejected (the key itself is never included — httpx
// strips query strings from error bodies).
func (p *Provider) getJSON(ctx context.Context, u string, out any) error {
	err := p.hc.GetJSON(ctx, httpx.Request{URL: u}, out)
	if err != nil && isAuthErr(err) {
		return fmt.Errorf("finnhub: request rejected, is the API key valid? %w", err)
	}
	return err
}

func isAuthErr(err error) bool {
	if err == nil {
		return false
	}
	s := err.Error()
	return strings.Contains(s, "HTTP 401") || strings.Contains(s, "HTTP 403") || strings.Contains(s, "Invalid API key")
}

func (p *Provider) queryURL(path string, q url.Values) string {
	q.Set("token", p.apiKey)
	return p.base + path + "?" + q.Encode()
}

// --- QuoteProvider ---------------------------------------------------------

type quoteResp struct {
	C  float64 `json:"c"`
	D  float64 `json:"d"`
	DP float64 `json:"dp"`
	H  float64 `json:"h"`
	L  float64 `json:"l"`
	O  float64 `json:"o"`
	PC float64 `json:"pc"`
	T  int64   `json:"t"`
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

	sem := make(chan struct{}, maxQuoteInFlight)
	var mu sync.Mutex
	var quotes []market.Quote
	var firstErr error
	var wg sync.WaitGroup
	for _, s := range syms {
		if ctx.Err() != nil {
			break
		}
		s := s
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			q, err := p.quote(ctx, s)
			if err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				return
			}
			if q == nil {
				return
			}
			mu.Lock()
			quotes = append(quotes, *q)
			mu.Unlock()
		}()
	}
	wg.Wait()
	if len(quotes) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return quotes, nil
}

func (p *Provider) quote(ctx context.Context, sym string) (*market.Quote, error) {
	var r quoteResp
	if err := p.getJSON(ctx, p.queryURL("/quote", url.Values{"symbol": {sym}}), &r); err != nil {
		return nil, err
	}
	// Finnhub reports unknown symbols as an all-zero payload (c==0 && t==0).
	if r.C == 0 && r.T == 0 {
		return nil, nil
	}
	q := &market.Quote{
		Symbol:    sym,
		Price:     r.C,
		Change:    r.D,
		ChangePct: r.DP,
		PrevClose: r.PC,
		Open:      r.O,
		High:      r.H,
		Low:       r.L,
		Time:      time.Unix(r.T, 0).UTC(),
		Source:    p.Name(),
	}
	return q, nil
}

// --- NewsProvider ----------------------------------------------------------

type newsResp struct {
	Category string `json:"category"`
	Datetime int64  `json:"datetime"`
	Headline string `json:"headline"`
	ID       int64  `json:"id"`
	Related  string `json:"related"`
	Source   string `json:"source"`
	Summary  string `json:"summary"`
	URL      string `json:"url"`
}

func (p *Provider) News(ctx context.Context, symbol string, limit int) ([]market.NewsItem, error) {
	var raw []newsResp
	if symbol == "" {
		if err := p.getJSON(ctx, p.queryURL("/news", url.Values{"category": {"general"}}), &raw); err != nil {
			return nil, err
		}
	} else {
		to := time.Now().UTC()
		from := to.Add(-7 * 24 * time.Hour)
		q := url.Values{
			"symbol": {symbol},
			"from":   {from.Format("2006-01-02")},
			"to":     {to.Format("2006-01-02")},
		}
		if err := p.getJSON(ctx, p.queryURL("/company-news", q), &raw); err != nil {
			return nil, err
		}
	}
	out := make([]market.NewsItem, 0, len(raw))
	for _, n := range raw {
		if n.URL == "" && n.Headline == "" {
			continue
		}
		id := strconv.FormatInt(n.ID, 10)
		if n.ID == 0 {
			id = urlHash(n.URL)
		}
		out = append(out, market.NewsItem{
			ID:        id,
			Title:     n.Headline,
			URL:       n.URL,
			Publisher: n.Source,
			Summary:   n.Summary,
			Symbols:   splitSymbols(n.Related),
			Published: time.Unix(n.Datetime, 0).UTC(),
			Source:    p.Name(),
		})
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	if len(out) == 0 {
		return nil, market.ErrNotFound
	}
	return out, nil
}

func splitSymbols(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		p = strings.ToUpper(strings.TrimSpace(p))
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func urlHash(s string) string {
	h := fnv.New32a()
	_, _ = h.Write([]byte(s))
	return fmt.Sprintf("%08x", h.Sum32())
}

// --- ProfileProvider -------------------------------------------------------

type profileResp struct {
	Name                 string  `json:"name"`
	FinnhubIndustry      string  `json:"finnhubIndustry"`
	Exchange             string  `json:"exchange"`
	Weburl               string  `json:"weburl"`
	Country              string  `json:"country"`
	Description          string  `json:"description"`
	MarketCapitalization float64 `json:"marketCapitalization"` // millions
}

func (p *Provider) Profile(ctx context.Context, symbol string) (*market.Profile, error) {
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	var r profileResp
	if err := p.getJSON(ctx, p.queryURL("/stock/profile2", url.Values{"symbol": {symbol}}), &r); err != nil {
		return nil, err
	}
	if r.Name == "" && r.Exchange == "" {
		return nil, market.ErrNotFound
	}
	pr := &market.Profile{
		Symbol:      symbol,
		Name:        r.Name,
		Description: r.Description,
		Industry:    r.FinnhubIndustry,
		Exchange:    r.Exchange,
		Website:     r.Weburl,
		Country:     r.Country,
		Source:      p.Name(),
	}
	if r.MarketCapitalization > 0 {
		pr.KeyStats = append(pr.KeyStats, market.KeyValue{
			Label: "Market Cap",
			Value: formatMarketCap(r.MarketCapitalization),
		})
	}
	return pr, nil
}

func formatMarketCap(millions float64) string {
	v := millions * 1e6
	switch {
	case v >= 1e12:
		return fmt.Sprintf("$%.2fT", v/1e12)
	case v >= 1e9:
		return fmt.Sprintf("$%.2fB", v/1e9)
	case v >= 1e6:
		return fmt.Sprintf("$%.2fM", v/1e6)
	default:
		return fmt.Sprintf("$%.0f", v)
	}
}

// --- SearchProvider --------------------------------------------------------

type searchResp struct {
	Count  int `json:"count"`
	Result []struct {
		Description   string `json:"description"`
		DisplaySymbol string `json:"displaySymbol"`
		Symbol        string `json:"symbol"`
		Type          string `json:"type"`
	} `json:"result"`
}

func (p *Provider) Search(ctx context.Context, query string, limit int) ([]market.SearchResult, error) {
	var r searchResp
	if err := p.getJSON(ctx, p.queryURL("/search", url.Values{"q": {query}}), &r); err != nil {
		return nil, err
	}
	out := make([]market.SearchResult, 0, len(r.Result))
	for _, res := range r.Result {
		sym := res.Symbol
		if sym == "" {
			sym = res.DisplaySymbol
		}
		if sym == "" {
			continue
		}
		out = append(out, market.SearchResult{
			Symbol: strings.ToUpper(sym),
			Name:   res.Description,
			Class:  classFromType(res.Type),
			Source: p.Name(),
		})
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	if len(out) == 0 {
		return nil, market.ErrNotFound
	}
	return out, nil
}

func classFromType(t string) market.AssetClass {
	if strings.EqualFold(t, "ETF") {
		return market.ETF
	}
	return market.Stock
}

// --- CalendarProvider ------------------------------------------------------

type earningsResp struct {
	EarningsCalendar []struct {
		Date        string   `json:"date"`
		EPSActual   *float64 `json:"epsActual"`
		EPSEstimate *float64 `json:"epsEstimate"`
		Hour        string   `json:"hour"`
		Symbol      string   `json:"symbol"`
		Year        int      `json:"year"`
	} `json:"earningsCalendar"`
}

func (p *Provider) Earnings(ctx context.Context, date string) ([]market.EarningsEvent, error) {
	var r earningsResp
	q := url.Values{"from": {date}, "to": {date}}
	if err := p.getJSON(ctx, p.queryURL("/calendar/earnings", q), &r); err != nil {
		return nil, err
	}
	out := make([]market.EarningsEvent, 0, len(r.EarningsCalendar))
	for _, e := range r.EarningsCalendar {
		if e.Symbol == "" {
			continue
		}
		out = append(out, market.EarningsEvent{
			Symbol:      strings.ToUpper(e.Symbol),
			Date:        e.Date,
			Time:        mapHour(e.Hour),
			EPSForecast: e.EPSEstimate,
		})
	}
	if len(out) == 0 {
		return nil, market.ErrNotFound
	}
	return out, nil
}

func mapHour(h string) string {
	switch strings.ToLower(h) {
	case "bmo":
		return "pre"
	case "amc":
		return "post"
	}
	return ""
}
