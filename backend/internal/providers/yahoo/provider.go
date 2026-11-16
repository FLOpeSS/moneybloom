// Package yahoo adapts Yahoo Finance's unofficial endpoints (keyless, cookie+crumb) to the market capability interfaces.
package yahoo

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

var (
	_ market.ChartProvider  = (*Provider)(nil)
	_ market.QuoteProvider  = (*Provider)(nil)
	_ market.SearchProvider = (*Provider)(nil)
)

const (
	defaultFC    = "https://fc.yahoo.com"
	defaultCrumb = "https://query2.finance.yahoo.com"
	defaultBase  = "https://query1.finance.yahoo.com"
	credTTL      = time.Hour
)

// Provider implements chart, quote and search against Yahoo Finance's
// unofficial endpoints. Data calls need a cookie+crumb obtained from a
// dedicated cookiejar-backed client.
type Provider struct {
	hc *httpx.Client

	jar *cookiejar.Jar
	jc  *http.Client // dedicated handshake client (fc.yahoo.com + getcrumb)

	fcBase    string
	crumbBase string
	base      string

	mu      sync.Mutex
	cookie  string
	crumb   string
	fetched time.Time
}

func New(hc *httpx.Client) *Provider {
	jar, _ := cookiejar.New(nil)
	return &Provider{
		hc:        hc,
		jar:       jar,
		jc:        &http.Client{Timeout: 10 * time.Second, Jar: jar},
		fcBase:    defaultFC,
		crumbBase: defaultCrumb,
		base:      defaultBase,
	}
}

func (p *Provider) Name() string { return "yahoo" }

// --- handshake -------------------------------------------------------------

// creds returns the cached cookie+crumb, refreshing them if stale.
func (p *Provider) creds(ctx context.Context) (cookie, crumb string, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cookie != "" && time.Since(p.fetched) < credTTL {
		return p.cookie, p.crumb, nil
	}
	cookie, crumb, err = p.handshakeLocked(ctx)
	if err != nil {
		return "", "", err
	}
	p.cookie, p.crumb, p.fetched = cookie, crumb, time.Now()
	return cookie, crumb, nil
}

func (p *Provider) invalidate() {
	p.mu.Lock()
	p.cookie, p.crumb = "", ""
	p.mu.Unlock()
}

// handshakeLocked obtains the A3/A1 cookies (from fc.yahoo.com, any status)
// and a crumb (from query2). Returns market.ErrRateLimited on a 429.
func (p *Provider) handshakeLocked(ctx context.Context) (string, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.fcBase+"/", nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", httpx.BrowserUA)
	resp, err := p.jc.Do(req)
	if err != nil {
		return "", "", err
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		resp.Body.Close()
		return "", "", market.ErrRateLimited
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()

	crumbReq, err := http.NewRequestWithContext(ctx, http.MethodGet, p.crumbBase+"/v1/test/getcrumb", nil)
	if err != nil {
		return "", "", err
	}
	crumbReq.Header.Set("User-Agent", httpx.BrowserUA)
	cresp, err := p.jc.Do(crumbReq)
	if err != nil {
		return "", "", err
	}
	defer cresp.Body.Close()
	if cresp.StatusCode == http.StatusTooManyRequests {
		return "", "", market.ErrRateLimited
	}
	body, err := io.ReadAll(io.LimitReader(cresp.Body, 4096))
	if err != nil {
		return "", "", err
	}
	if cresp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("yahoo: getcrumb: HTTP %d", cresp.StatusCode)
	}
	crumb := strings.TrimSpace(string(body))
	if crumb == "" {
		return "", "", fmt.Errorf("yahoo: empty crumb")
	}
	return p.cookieHeader(), crumb, nil
}

// cookieHeader serialises the cookies the jar holds for the fc host into a
// Cookie header for httpx data calls.
func (p *Provider) cookieHeader() string {
	u, err := url.Parse(p.fcBase)
	if err != nil {
		return ""
	}
	var parts []string
	for _, c := range p.jar.Cookies(u) {
		parts = append(parts, c.Name+"="+c.Value)
	}
	return strings.Join(parts, "; ")
}

// --- data calls ------------------------------------------------------------

func (p *Provider) buildURL(path, crumb string, withCrumb bool) string {
	u := p.base + path
	if withCrumb {
		sep := "?"
		if strings.Contains(path, "?") {
			sep = "&"
		}
		u += sep + "crumb=" + url.QueryEscape(crumb)
	}
	return u
}

func (p *Provider) doGet(ctx context.Context, u, cookie string, out any) error {
	return p.hc.GetJSON(ctx, httpx.Request{
		URL:     u,
		Headers: map[string]string{"Cookie": cookie},
	}, out)
}

func isAuthErr(err error) bool {
	return err != nil && strings.Contains(err.Error(), "HTTP 401")
}

// getJSON performs a data call, refreshing the cookie+crumb once on a 401.
func (p *Provider) getJSON(ctx context.Context, path string, withCrumb bool, out any) error {
	cookie, crumb, err := p.creds(ctx)
	if err != nil {
		return err
	}
	err = p.doGet(ctx, p.buildURL(path, crumb, withCrumb), cookie, out)
	if isAuthErr(err) {
		p.invalidate()
		cookie, crumb, err = p.creds(ctx)
		if err != nil {
			return err
		}
		err = p.doGet(ctx, p.buildURL(path, crumb, withCrumb), cookie, out)
	}
	return err
}

// --- ChartProvider ---------------------------------------------------------

func chartParams(r market.Range) (rangeStr, interval string, ok bool) {
	switch r {
	case market.Range1D:
		return "1d", "5m", true
	case market.Range5D:
		return "5d", "15m", true
	case market.Range1M:
		return "1mo", "1d", true
	case market.Range6M:
		return "6mo", "1d", true
	case market.RangeYTD:
		return "ytd", "1d", true
	case market.Range1Y:
		return "1y", "1d", true
	case market.Range5Y:
		return "5y", "1wk", true
	case market.RangeMax:
		return "max", "1mo", true
	}
	return "", "", false
}

type chartResp struct {
	Chart struct {
		Result []struct {
			Meta struct {
				Symbol             string  `json:"symbol"`
				ChartPreviousClose float64 `json:"chartPreviousClose"`
				PreviousClose      float64 `json:"previousClose"`
			} `json:"meta"`
			Timestamp  []int64 `json:"timestamp"`
			Indicators struct {
				Quote []struct {
					Open   []*float64 `json:"open"`
					High   []*float64 `json:"high"`
					Low    []*float64 `json:"low"`
					Close  []*float64 `json:"close"`
					Volume []*float64 `json:"volume"`
				} `json:"quote"`
			} `json:"indicators"`
		} `json:"result"`
	} `json:"chart"`
}

func (p *Provider) Chart(ctx context.Context, symbol string, r market.Range) (*market.Chart, error) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	rangeStr, interval, ok := chartParams(r)
	if !ok {
		return nil, market.ErrUnsupported
	}
	ysym := sym
	if b, q, ok := market.ParseFXPair(sym); ok {
		ysym = fxToYahoo(b, q)
	}
	path := "/v8/finance/chart/" + url.PathEscape(ysym) + "?range=" + rangeStr + "&interval=" + interval
	var resp chartResp
	if err := p.getJSON(ctx, path, false, &resp); err != nil {
		return nil, err
	}
	if len(resp.Chart.Result) == 0 {
		return nil, market.ErrNotFound
	}
	res := resp.Chart.Result[0]
	candles := make([]market.Candle, 0, len(res.Timestamp))
	if len(res.Indicators.Quote) > 0 {
		q := res.Indicators.Quote[0]
		for i, ts := range res.Timestamp {
			o := atPtr(q.Open, i)
			h := atPtr(q.High, i)
			l := atPtr(q.Low, i)
			c := atPtr(q.Close, i)
			if o == nil || h == nil || l == nil || c == nil {
				continue // nulls skipped
			}
			cd := market.Candle{Time: ts, Open: *o, High: *h, Low: *l, Close: *c}
			if v := atPtr(q.Volume, i); v != nil {
				cd.Volume = *v
			}
			candles = append(candles, cd)
		}
	}
	if len(candles) == 0 {
		return nil, market.ErrNotFound
	}
	prevClose := res.Meta.ChartPreviousClose
	if prevClose == 0 {
		prevClose = res.Meta.PreviousClose
	}
	return &market.Chart{
		Symbol:    sym,
		Range:     r,
		Interval:  interval,
		PrevClose: prevClose,
		Candles:   candles,
		Source:    p.Name(),
	}, nil
}

func atPtr(a []*float64, i int) *float64 {
	if i >= 0 && i < len(a) {
		return a[i]
	}
	return nil
}

// --- QuoteProvider ---------------------------------------------------------

type yQuote struct {
	Symbol                     string   `json:"symbol"`
	ShortName                  string   `json:"shortName"`
	LongName                   string   `json:"longName"`
	QuoteType                  string   `json:"quoteType"`
	RegularMarketPrice         *float64 `json:"regularMarketPrice"`
	RegularMarketChange        *float64 `json:"regularMarketChange"`
	RegularMarketChangePercent *float64 `json:"regularMarketChangePercent"`
	RegularMarketPreviousClose *float64 `json:"regularMarketPreviousClose"`
	RegularMarketOpen          *float64 `json:"regularMarketOpen"`
	RegularMarketDayHigh       *float64 `json:"regularMarketDayHigh"`
	RegularMarketDayLow        *float64 `json:"regularMarketDayLow"`
	RegularMarketVolume        *float64 `json:"regularMarketVolume"`
	RegularMarketTime          *int64   `json:"regularMarketTime"`
	Currency                   string   `json:"currency"`
	MarketState                string   `json:"marketState"`
}

type quoteResp struct {
	QuoteResponse struct {
		Result []yQuote        `json:"result"`
		Error  json.RawMessage `json:"error"`
	} `json:"quoteResponse"`
}

func (p *Provider) Quotes(ctx context.Context, symbols []string) ([]market.Quote, error) {
	var syms []string
	fxBack := map[string]string{} // Yahoo FX symbol → canonical pair
	seen := map[string]bool{}
	for _, s := range symbols {
		up := strings.ToUpper(strings.TrimSpace(s))
		if up == "" || seen[up] {
			continue
		}
		seen[up] = true
		ysym := up
		if b, q, ok := market.ParseFXPair(up); ok {
			ysym = fxToYahoo(b, q)
			fxBack[ysym] = up
		}
		syms = append(syms, ysym)
	}
	if len(syms) == 0 {
		return nil, nil
	}
	path := "/v7/finance/quote?symbols=" + url.QueryEscape(strings.Join(syms, ","))
	var resp quoteResp
	if err := p.getJSON(ctx, path, true, &resp); err != nil {
		return nil, err
	}
	out := make([]market.Quote, 0, len(resp.QuoteResponse.Result))
	for _, r := range resp.QuoteResponse.Result {
		if r.Symbol == "" || r.RegularMarketPrice == nil {
			continue
		}
		sym := strings.ToUpper(r.Symbol)
		if canon, ok := fxBack[sym]; ok {
			sym = canon
		}
		q := market.Quote{
			Symbol:   sym,
			Name:     r.ShortName,
			Class:    classFromQuoteType(r.QuoteType),
			Price:    *r.RegularMarketPrice,
			Currency: r.Currency,
			Source:   p.Name(),
		}
		if q.Name == "" {
			q.Name = r.LongName
		}
		if r.RegularMarketChange != nil {
			q.Change = *r.RegularMarketChange
		}
		if r.RegularMarketChangePercent != nil {
			q.ChangePct = *r.RegularMarketChangePercent
		}
		if r.RegularMarketPreviousClose != nil {
			q.PrevClose = *r.RegularMarketPreviousClose
		}
		if r.RegularMarketOpen != nil {
			q.Open = *r.RegularMarketOpen
		}
		if r.RegularMarketDayHigh != nil {
			q.High = *r.RegularMarketDayHigh
		}
		if r.RegularMarketDayLow != nil {
			q.Low = *r.RegularMarketDayLow
		}
		if r.RegularMarketVolume != nil {
			q.Volume = *r.RegularMarketVolume
		}
		if r.RegularMarketTime != nil {
			q.Time = time.Unix(*r.RegularMarketTime, 0).UTC()
		}
		q.MarketState = mapState(r.MarketState)
		out = append(out, q)
	}
	return out, nil
}

func classFromQuoteType(t string) market.AssetClass {
	switch t {
	case "EQUITY":
		return market.Stock
	case "ETF":
		return market.ETF
	case "INDEX":
		return market.Index
	case "CRYPTOCURRENCY":
		return market.Crypto
	case "CURRENCY":
		return market.FX
	default:
		return market.Stock
	}
}

// fxToYahoo maps a canonical pair to a Yahoo FX symbol: base USD → "BRL=X",
// otherwise "EURBRL=X".
func fxToYahoo(base, quote string) string {
	if base == "USD" {
		return quote + "=X"
	}
	return base + quote + "=X"
}

// yahooFXToCanonical maps a Yahoo FX symbol ("BRL=X", "EURBRL=X") back to the
// canonical pair, validating both legs are fiat.
func yahooFXToCanonical(sym string) (string, bool) {
	up := strings.ToUpper(strings.TrimSpace(sym))
	up = strings.TrimSuffix(up, "=X")
	switch len(up) {
	case 3:
		if market.IsFiat(up) {
			return "USD-" + up, true
		}
	case 6:
		b, q := up[:3], up[3:]
		if market.IsFiat(b) && market.IsFiat(q) && b != q {
			return b + "-" + q, true
		}
	}
	return "", false
}

func mapState(s string) string {
	switch s {
	case "PRE", "PREPRE":
		return "pre"
	case "POST", "POSTPOST":
		return "post"
	case "REGULAR":
		return "regular"
	}
	return "closed"
}

// --- SearchProvider --------------------------------------------------------

type ySearchQuote struct {
	Exchange  string `json:"exchange"`
	ShortName string `json:"shortname"`
	LongName  string `json:"longname"`
	QuoteType string `json:"quoteType"`
	Symbol    string `json:"symbol"`
}

type searchResp struct {
	Quotes []ySearchQuote `json:"quotes"`
}

func (p *Provider) Search(ctx context.Context, query string, limit int) ([]market.SearchResult, error) {
	path := "/v1/finance/search?q=" + url.QueryEscape(query) + "&quotesCount=10&newsCount=0"
	var resp searchResp
	if err := p.getJSON(ctx, path, false, &resp); err != nil {
		return nil, err
	}
	out := make([]market.SearchResult, 0, len(resp.Quotes))
	for _, q := range resp.Quotes {
		if q.QuoteType == "CURRENCY" {
			canon, ok := yahooFXToCanonical(q.Symbol)
			if !ok {
				continue
			}
			name := q.ShortName
			if name == "" {
				name = q.LongName
			}
			out = append(out, market.SearchResult{
				Symbol:   canon,
				Name:     name,
				Class:    market.FX,
				Exchange: q.Exchange,
				Source:   p.Name(),
			})
			continue
		}
		if !usableSearchHit(q.Symbol, q.QuoteType) {
			continue
		}
		name := q.ShortName
		if name == "" {
			name = q.LongName
		}
		out = append(out, market.SearchResult{
			Symbol:   strings.ToUpper(q.Symbol),
			Name:     name,
			Class:    classFromQuoteType(q.QuoteType),
			Exchange: q.Exchange,
			Source:   p.Name(),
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

// usableSearchHit keeps results the rest of MoneyBloom can quote and chart:
// US-listed equities/ETFs (no "=F" futures, "^" indices or ".DE"-style
// foreign listings) and USD crypto pairs.
func usableSearchHit(symbol, quoteType string) bool {
	switch {
	case symbol == "":
		return false
	case quoteType == "CRYPTOCURRENCY":
		return strings.HasSuffix(strings.ToUpper(symbol), "-USD")
	case quoteType != "EQUITY" && quoteType != "ETF":
		return false
	}
	return !strings.ContainsAny(symbol, "=^.")
}
