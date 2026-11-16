// Package nasdaq adapts the public api.nasdaq.com JSON API (keyless) to the
// market capability interfaces.
package nasdaq

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

const (
	baseHost       = "https://api.nasdaq.com"
	wwwBaseHost    = "https://www.nasdaq.com"
	watchlistChunk = 20
)

// Common ETF symbols resolved as assetclass=etf (the watchlist endpoint is
// picky about the class matching the security).
var etfSeed = []string{
	"SPY", "QQQ", "DIA", "IWM", "VTI", "VOO", "TLT", "GLD", "SLV", "USO",
	"HYG", "LQD", "EEM", "EFA", "XLF", "XLK", "XLE", "XLV", "ARKK", "SMH",
	"SOXX", "IBIT",
}

// Common index symbols resolved as assetclass=index.
var indexSeed = []string{"COMP", "NDX", "NYA", "RUI"}

type Provider struct {
	hc *httpx.Client

	base    string // api host, default https://api.nasdaq.com
	wwwBase string // www host (news), default https://www.nasdaq.com

	mu      sync.Mutex
	classes map[string]string // upper symbol -> "stocks"|"etf"|"index"
}

func New(hc *httpx.Client) *Provider {
	p := &Provider{
		hc:      hc,
		base:    baseHost,
		wwwBase: wwwBaseHost,
		classes: make(map[string]string),
	}
	for _, s := range etfSeed {
		p.classes[s] = "etf"
	}
	for _, s := range indexSeed {
		p.classes[s] = "index"
	}
	return p
}

func (p *Provider) Name() string { return "nasdaq" }

var (
	_ market.QuoteProvider        = (*Provider)(nil)
	_ market.ChartProvider        = (*Provider)(nil)
	_ market.SearchProvider       = (*Provider)(nil)
	_ market.NewsProvider         = (*Provider)(nil)
	_ market.ProfileProvider      = (*Provider)(nil)
	_ market.FinancialsProvider   = (*Provider)(nil)
	_ market.MoversProvider       = (*Provider)(nil)
	_ market.CalendarProvider     = (*Provider)(nil)
	_ market.MarketStatusProvider = (*Provider)(nil)
)

// apiURL joins a path onto the api host.
func (p *Provider) apiURL(path string) string { return p.base + path }

// wwwURL joins a path onto the www host (news lives there).
func (p *Provider) wwwURL(path string) string { return p.wwwBase + path }

// class returns the cached/seed asset class for an upper-case symbol,
// defaulting to "stocks".
func (p *Provider) class(sym string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if c, ok := p.classes[sym]; ok {
		return c
	}
	return "stocks"
}

// setClass remembers a resolved asset class.
func (p *Provider) setClass(sym, class string) {
	if class == "" {
		return
	}
	p.mu.Lock()
	p.classes[sym] = class
	p.mu.Unlock()
}

// classFromAsset maps Nasdaq's assetClass strings to our internal class key.
func classFromAsset(asset string) string {
	switch strings.ToUpper(asset) {
	case "ETF":
		return "etf"
	case "INDEX":
		return "index"
	default:
		return "stocks"
	}
}

// toAssetClass maps Nasdaq's asset strings to the market.AssetClass enum.
func toAssetClass(asset string) market.AssetClass {
	switch strings.ToUpper(asset) {
	case "ETF":
		return market.ETF
	case "INDEX":
		return market.Index
	default:
		return market.Stock
	}
}

// envelope is the common {"data":..., "status":{...}} wrapper every endpoint uses.
type envelope struct {
	Data   json.RawMessage `json:"data"`
	Status struct {
		RCode int `json:"rCode"`
	} `json:"status"`
}

// getData performs a GET and unmarshals the `data` member into out, returning
// market.ErrNotFound when data is null or absent.
func (p *Provider) getData(ctx context.Context, u string, out any) error {
	var env envelope
	if err := p.hc.GetJSON(ctx, httpx.Request{URL: u}, &env); err != nil {
		return err
	}
	if len(env.Data) == 0 || string(env.Data) == "null" {
		return market.ErrNotFound
	}
	if err := json.Unmarshal(env.Data, out); err != nil {
		return fmt.Errorf("decode nasdaq data: %w", err)
	}
	return nil
}

// getRaw performs a GET and returns the raw `data` member (nil for null).
func (p *Provider) getRaw(ctx context.Context, u string) (json.RawMessage, error) {
	var env envelope
	if err := p.hc.GetJSON(ctx, httpx.Request{URL: u}, &env); err != nil {
		return nil, err
	}
	if len(env.Data) == 0 || string(env.Data) == "null" {
		return nil, market.ErrNotFound
	}
	return env.Data, nil
}

// numFromRaw parses a JSON value that may be a number or a formatted string
// ("$357.31", "25,136.27") into a float64.
func numFromRaw(raw json.RawMessage) (float64, bool) {
	if len(raw) == 0 {
		return 0, false
	}
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return 0, false
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		return f, true
	}
	var str string
	if err := json.Unmarshal(raw, &str); err == nil {
		return httpx.Num(str)
	}
	return 0, false
}

// numPtrFromRaw returns nil when the JSON value is null or non-numeric.
func numPtrFromRaw(raw json.RawMessage) *float64 {
	if f, ok := numFromRaw(raw); ok {
		return &f
	}
	return nil
}

// rawToDisplay renders a JSON scalar as a display string.
func rawToDisplay(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return ""
	}
	var str string
	if err := json.Unmarshal(raw, &str); err == nil {
		return str
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return s
}

// parseTime handles the two timestamp shapes Nasdaq emits (RFC3339 with a
// zone/fraction, or a bare "2006-01-02T15:04:05").
func parseTime(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// marketState maps Nasdaq's display status to the wire enum.
func marketState(s string) string {
	switch strings.TrimSpace(s) {
	case "Pre Market":
		return "pre"
	case "Market Open":
		return "regular"
	case "After Hours":
		return "post"
	default:
		return "closed"
	}
}

func sortedKeys(m map[string]string) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

func chunkKeys(keys []string, n int) [][]string {
	var out [][]string
	for i := 0; i < len(keys); i += n {
		j := i + n
		if j > len(keys) {
			j = len(keys)
		}
		out = append(out, keys[i:j])
	}
	return out
}

// kvPairs is a JSON object of {"label":…, "value":…} entries, ordered.
type kvPair struct {
	Label string          `json:"label"`
	Value json.RawMessage `json:"value"`
}

// parseKeyValues decodes a JSON object of kvPair values preserving key order.
func parseKeyValues(raw json.RawMessage) ([]market.KeyValue, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, fmt.Errorf("expected object")
	}
	var out []market.KeyValue
	for dec.More() {
		// Consume the JSON object key; the label lives inside the value pair.
		if _, err := dec.Token(); err != nil {
			return nil, err
		}
		var kv kvPair
		if err := dec.Decode(&kv); err != nil {
			return nil, err
		}
		out = append(out, market.KeyValue{Label: kv.Label, Value: rawToDisplay(kv.Value)})
	}
	return out, nil
}

// quoteParams builds the repeated symbol=<lower>|<class> query string.
func quoteParams(want map[string]string) string {
	q := url.Values{}
	for _, s := range sortedKeys(want) {
		q.Add("symbol", strings.ToLower(s)+"|"+want[s])
	}
	return q.Encode()
}
