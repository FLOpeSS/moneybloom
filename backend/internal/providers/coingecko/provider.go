// Package coingecko adapts the CoinGecko public API (keyless) to the market
// capability interfaces. It is deliberately frugal: crypto quotes are fetched
// in one batched /coins/markets call, and ticker→id resolution is cached.
package coingecko

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

const defaultBase = "https://api.coingecko.com/api/v3"

// Provider implements market.CryptoProvider, market.QuoteProvider (crypto
// symbols only), market.ChartProvider (crypto symbols only) and
// market.SearchProvider.
type Provider struct {
	hc   *httpx.Client
	base string

	mu       sync.Mutex
	resolved map[string]string // ticker → coin id, learned lazily from /search
}

func New(hc *httpx.Client) *Provider {
	return &Provider{hc: hc, base: defaultBase, resolved: map[string]string{}}
}

func (p *Provider) Name() string { return "coingecko" }

var (
	_ market.CryptoProvider = (*Provider)(nil)
	_ market.QuoteProvider  = (*Provider)(nil)
	_ market.ChartProvider  = (*Provider)(nil)
	_ market.SearchProvider = (*Provider)(nil)
)

// seed maps upper-case tickers to CoinGecko ids for the top coins by market
// cap, so common quotes never need a /search round-trip.
var seed = map[string]string{
	"BTC":   "bitcoin",
	"ETH":   "ethereum",
	"USDT":  "tether",
	"BNB":   "binancecoin",
	"SOL":   "solana",
	"XRP":   "ripple",
	"USDC":  "usd-coin",
	"DOGE":  "dogecoin",
	"ADA":   "cardano",
	"TRX":   "tron",
	"AVAX":  "avalanche-2",
	"LINK":  "chainlink",
	"DOT":   "polkadot",
	"LTC":   "litecoin",
	"SHIB":  "shiba-inu",
	"BCH":   "bitcoin-cash",
	"XLM":   "stellar",
	"UNI":   "uniswap",
	"NEAR":  "near",
	"APT":   "aptos",
	"SUI":   "sui",
	"TON":   "the-open-network",
	"ICP":   "internet-computer",
	"XMR":   "monero",
	"FIL":   "filecoin",
	"ATOM":  "cosmos",
	"ETC":   "ethereum-classic",
	"HBAR":  "hedera-hashgraph",
	"XTZ":   "tezos",
	"EOS":   "eos",
	"AAVE":  "aave",
	"CRO":   "crypto-com-chain",
	"ALGO":  "algorand",
	"VET":   "vechain",
	"MKR":   "maker",
	"QNT":   "quant-network",
	"GRT":   "the-graph",
	"THETA": "theta-token",
	"FLOW":  "flow",
	"CHZ":   "chiliz",
	"ZEC":   "zcash",
	"DAI":   "dai",
	"USDE":  "ethena-usde",
	"LEO":   "leo-token",
}

// baseTicker returns the ticker part of a "BTC-USD" crypto symbol, or "" when
// sym is not crypto-quoted-in-USD.
func baseTicker(sym string) string {
	if strings.HasSuffix(sym, "-USD") && len(sym) > 4 {
		return sym[:len(sym)-4]
	}
	return ""
}

// resolve maps a base ticker to a CoinGecko id, using the seed map then a
// cached /search lookup (exact-symbol match with the best market-cap rank).
func (p *Provider) resolve(ctx context.Context, base string) (string, error) {
	if id, ok := seed[base]; ok {
		return id, nil
	}
	p.mu.Lock()
	id, ok := p.resolved[base]
	p.mu.Unlock()
	if ok {
		return id, nil
	}

	var res searchResponse
	u := p.base + "/search?query=" + url.QueryEscape(base)
	if err := p.hc.GetJSON(ctx, httpx.Request{URL: u}, &res); err != nil {
		return "", err
	}
	best := ""
	bestRank := int(^uint(0) >> 1)
	for _, c := range res.Coins {
		rank := c.MarketCapRank
		if rank <= 0 {
			rank = bestRank - 1 // unranked coins lose to any ranked match
		}
		if strings.EqualFold(c.Symbol, base) && (best == "" || rank < bestRank) {
			best = c.ID
			bestRank = rank
		}
	}
	if best == "" {
		return "", market.ErrNotFound
	}
	p.mu.Lock()
	p.resolved[base] = best
	p.mu.Unlock()
	return best, nil
}

// Quotes returns quotes for the crypto symbols among the input. Non-crypto
// symbols are omitted; unknown bases are simply skipped.
func (p *Provider) Quotes(ctx context.Context, symbols []string) ([]market.Quote, error) {
	order := make(map[string]string, len(symbols)) // symbol → id
	var ids []string
	seen := map[string]bool{}
	for _, sym := range symbols {
		s := strings.ToUpper(strings.TrimSpace(sym))
		if _, _, ok := market.ParseFXPair(s); ok {
			continue // "EUR-USD" ends in "-USD" but is FX, not crypto
		}
		base := baseTicker(s)
		if base == "" || seen[s] {
			continue
		}
		id, err := p.resolve(ctx, base)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			continue // unknown or transiently unresolved: skip, don't fail the batch
		}
		seen[s] = true
		order[s] = id
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, nil
	}

	u := p.base + "/coins/markets?vs_currency=usd&ids=" + url.QueryEscape(strings.Join(ids, ",")) +
		"&order=market_cap_desc&per_page=250&page=1&sparkline=false&price_change_percentage=24h"
	var rows []coinMarket
	if err := p.hc.GetJSON(ctx, httpx.Request{URL: u}, &rows); err != nil {
		return nil, err
	}
	byID := make(map[string]coinMarket, len(rows))
	for _, r := range rows {
		byID[r.ID] = r
	}

	var out []market.Quote
	for _, sym := range symbols {
		s := strings.ToUpper(strings.TrimSpace(sym))
		id, ok := order[s]
		if !ok {
			continue
		}
		r, ok := byID[id]
		if !ok {
			continue
		}
		out = append(out, p.quoteFrom(s, r))
	}
	return out, nil
}

func (p *Provider) quoteFrom(sym string, r coinMarket) market.Quote {
	t, _ := time.Parse(time.RFC3339, r.LastUpdated)
	return market.Quote{
		Symbol:      sym,
		Name:        r.Name,
		Class:       market.Crypto,
		Price:       r.CurrentPrice,
		Change:      r.PriceChange24h,
		ChangePct:   r.PriceChangePct24h,
		High:        r.High24h,
		Low:         r.Low24h,
		Volume:      r.TotalVolume,
		MarketCap:   r.MarketCap,
		Currency:    "USD",
		MarketState: "regular",
		Time:        t,
		Source:      p.Name(),
	}
}

// Chart returns the price chart for a "XXX-USD" crypto symbol. Other symbols
// are unsupported.
func (p *Provider) Chart(ctx context.Context, symbol string, r market.Range) (*market.Chart, error) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	if _, _, ok := market.ParseFXPair(sym); ok {
		return nil, market.ErrUnsupported
	}
	base := baseTicker(sym)
	if base == "" {
		return nil, market.ErrUnsupported
	}
	id, err := p.resolve(ctx, base)
	if err != nil {
		if errors.Is(err, market.ErrNotFound) {
			return nil, market.ErrNotFound
		}
		return nil, err
	}
	chart, err := p.CryptoChart(ctx, id, rangeDays(r))
	if err != nil {
		return nil, err
	}
	chart.Symbol = sym
	chart.Range = r
	return chart, nil
}

// CryptoMarkets returns the top coins by market cap in the given quote currency.
func (p *Provider) CryptoMarkets(ctx context.Context, vsCurrency string, limit int) ([]market.CryptoAsset, error) {
	vs := strings.ToLower(strings.TrimSpace(vsCurrency))
	if vs == "" {
		vs = "usd"
	}
	if limit <= 0 {
		limit = 10
	}
	if limit > 250 {
		limit = 250
	}
	u := fmt.Sprintf("%s/coins/markets?vs_currency=%s&order=market_cap_desc&per_page=%d&page=1&sparkline=true&price_change_percentage=24h",
		p.base, url.QueryEscape(vs), limit)
	var rows []coinMarket
	if err := p.hc.GetJSON(ctx, httpx.Request{URL: u}, &rows); err != nil {
		return nil, err
	}
	out := make([]market.CryptoAsset, 0, len(rows))
	for _, r := range rows {
		a := market.CryptoAsset{
			ID:        r.ID,
			Symbol:    strings.ToUpper(r.Symbol),
			Name:      r.Name,
			Price:     r.CurrentPrice,
			ChangePct: r.PriceChangePct24h,
			MarketCap: r.MarketCap,
			Volume:    r.TotalVolume,
			Rank:      r.MarketCapRank,
			Image:     r.Image,
		}
		if r.SparklineIn7d != nil {
			a.Sparkline = r.SparklineIn7d.Price
		}
		out = append(out, a)
	}
	return out, nil
}

// CryptoChart returns OHLC candles for a coin id. days ≤ 0 means "max".
func (p *Provider) CryptoChart(ctx context.Context, id string, days int) (*market.Chart, error) {
	u := fmt.Sprintf("%s/coins/%s/ohlc?vs_currency=usd&days=%s",
		p.base, url.PathEscape(strings.ToLower(strings.TrimSpace(id))), ohlcDays(days))
	var rows [][]float64
	if err := p.hc.GetJSON(ctx, httpx.Request{URL: u}, &rows); err != nil {
		return nil, err
	}
	candles := make([]market.Candle, 0, len(rows))
	for _, r := range rows {
		if len(r) < 5 {
			continue
		}
		candles = append(candles, market.Candle{
			Time:  int64(r[0]) / 1000, // ms → unix seconds
			Open:  r[1],
			High:  r[2],
			Low:   r[3],
			Close: r[4],
		})
	}
	if len(candles) == 0 {
		return nil, market.ErrNotFound
	}
	return &market.Chart{
		Symbol:   strings.ToLower(strings.TrimSpace(id)),
		Interval: intervalFor(days),
		Candles:  candles,
		Source:   p.Name(),
	}, nil
}

// Search returns crypto matches from CoinGecko's /search endpoint.
func (p *Provider) Search(ctx context.Context, query string, limit int) ([]market.SearchResult, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = 20
	}
	u := p.base + "/search?query=" + url.QueryEscape(q)
	var res searchResponse
	if err := p.hc.GetJSON(ctx, httpx.Request{URL: u}, &res); err != nil {
		return nil, err
	}
	out := make([]market.SearchResult, 0, len(res.Coins))
	for _, c := range res.Coins {
		if len(out) >= limit {
			break
		}
		// Coin search is full of memecoins and tokenised stocks; only offer
		// established coins (ranked in the top 500 by market cap).
		if c.MarketCapRank <= 0 || c.MarketCapRank > 500 {
			continue
		}
		out = append(out, market.SearchResult{
			Symbol:   strings.ToUpper(c.Symbol) + "-USD",
			Name:     c.Name,
			Class:    market.Crypto,
			Exchange: "Crypto",
			Source:   p.Name(),
		})
	}
	return out, nil
}

// validDays are the OHLC windows CoinGecko accepts.
var validDays = []int{1, 7, 14, 30, 90, 180, 365}

// roundUp rounds a day count up to the nearest valid OHLC window.
func roundUp(days int) int {
	for _, v := range validDays {
		if days <= v {
			return v
		}
	}
	return 365
}

// ohlcDays turns an int window into the CoinGecko days query value.
func ohlcDays(days int) string {
	if days <= 0 {
		// "max" is rejected for public API users (error 10012), which cap
		// history at 365 days; use the widest allowed window instead.
		return "365"
	}
	return strconv.Itoa(roundUp(days))
}

// intervalFor reports the interval CoinGecko returns for a given window.
func intervalFor(days int) string {
	switch {
	case days <= 2:
		return "30m"
	case days <= 30:
		return "4h"
	default:
		return "4d"
	}
}

// rangeDays maps a chart range to a CoinGecko OHLC day count.
func rangeDays(r market.Range) int {
	switch r {
	case market.Range1D:
		return 1
	case market.Range5D:
		return 7
	case market.Range1M:
		return 30
	case market.Range6M:
		return 180
	case market.RangeYTD:
		return ytdDays()
	case market.Range1Y:
		return 365
	case market.Range5Y, market.RangeMax:
		return 0 // max
	}
	return 30
}

// ytdDays is the number of days elapsed this year (Jan 1 = 1), rounded up to
// the nearest valid OHLC window.
func ytdDays() int {
	now := time.Now()
	start := time.Date(now.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
	days := int(now.Sub(start).Hours()/24) + 1
	return roundUp(days)
}

type coinMarket struct {
	ID                string     `json:"id"`
	Symbol            string     `json:"symbol"`
	Name              string     `json:"name"`
	CurrentPrice      float64    `json:"current_price"`
	PriceChange24h    float64    `json:"price_change_24h"`
	PriceChangePct24h float64    `json:"price_change_percentage_24h"`
	High24h           float64    `json:"high_24h"`
	Low24h            float64    `json:"low_24h"`
	TotalVolume       float64    `json:"total_volume"`
	MarketCap         float64    `json:"market_cap"`
	MarketCapRank     int        `json:"market_cap_rank"`
	Image             string     `json:"image"`
	LastUpdated       string     `json:"last_updated"`
	SparklineIn7d     *sparkline `json:"sparkline_in_7d"`
}

type sparkline struct {
	Price []float64 `json:"price"`
}

type searchResponse struct {
	Coins []searchCoin `json:"coins"`
}

type searchCoin struct {
	ID            string `json:"id"`
	Symbol        string `json:"symbol"`
	Name          string `json:"name"`
	MarketCapRank int    `json:"market_cap_rank"`
}
