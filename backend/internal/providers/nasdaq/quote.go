package nasdaq

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"sync"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

type watchlistItem struct {
	Symbol            string          `json:"symbol"`
	CompanyName       string          `json:"companyName"`
	LastSalePrice     string          `json:"lastSalePrice"`
	NetChange         string          `json:"netChange"`
	PercentageChange  string          `json:"percentageChange"`
	Volume            string          `json:"volume"`
	AssetClass        string          `json:"assetClass"`
	PreviousClose     json.RawMessage `json:"previousClosePrice"`
	Opening           json.RawMessage `json:"openingPrice"`
	MarketStatus      string          `json:"marketStatus"`
	LastTradeDateTime string          `json:"lastTradeTimestampDateTime"`
}

// watchlistOne issues a single watchlist request for symbol→class and returns
// the found items (keyed by upper symbol) and the symbols that came back missing.
func (p *Provider) watchlistOne(ctx context.Context, want map[string]string) (map[string]*watchlistItem, []string, error) {
	u := p.apiURL("/api/quote/watchlist?") + quoteParams(want)
	var env envelope
	if err := p.hc.GetJSON(ctx, httpx.Request{URL: u}, &env); err != nil {
		return nil, nil, err
	}
	found := make(map[string]*watchlistItem, len(want))
	if len(env.Data) > 0 && string(env.Data) != "null" {
		var items []watchlistItem
		if err := json.Unmarshal(env.Data, &items); err != nil {
			return nil, nil, err
		}
		for i := range items {
			found[strings.ToUpper(items[i].Symbol)] = &items[i]
		}
	}
	var missing []string
	for s := range want {
		if _, ok := found[s]; !ok {
			missing = append(missing, s)
		}
	}
	sort.Strings(missing)
	return found, missing, nil
}

// watchlist fetches symbol→class in concurrent chunks of watchlistChunk.
func (p *Provider) watchlist(ctx context.Context, want map[string]string) (map[string]*watchlistItem, []string, error) {
	if len(want) == 0 {
		return nil, nil, nil
	}
	keys := sortedKeys(want)
	chunks := chunkKeys(keys, watchlistChunk)

	found := make(map[string]*watchlistItem)
	var missing []string

	var mu sync.Mutex
	var wg sync.WaitGroup
	errs := make([]error, len(chunks))

	for i, ch := range chunks {
		wg.Add(1)
		go func(i int, ch []string) {
			defer wg.Done()
			m := make(map[string]string, len(ch))
			for _, s := range ch {
				m[s] = want[s]
			}
			f, miss, err := p.watchlistOne(ctx, m)
			mu.Lock()
			for s, it := range f {
				found[s] = it
			}
			missing = append(missing, miss...)
			errs[i] = err
			mu.Unlock()
		}(i, ch)
	}
	wg.Wait()

	for _, err := range errs {
		if err != nil {
			if len(found) == 0 {
				return nil, nil, err
			}
			// partial success: keep what we got, but still surface a hard
			// failure only if nothing at all was resolved.
			return found, missing, err
		}
	}
	sort.Strings(missing)
	return found, missing, nil
}

// batchByClass re-fetches symbols under a single asset class (used for the
// stocks→etf→index fallback).
func (p *Provider) batchByClass(ctx context.Context, syms []string, class string) (map[string]*watchlistItem, []string, error) {
	m := make(map[string]string, len(syms))
	for _, s := range syms {
		m[s] = class
	}
	return p.watchlist(ctx, m)
}

func (p *Provider) Quotes(ctx context.Context, symbols []string) ([]market.Quote, error) {
	// Normalise and drop symbols this provider cannot serve (crypto and FX).
	want := make(map[string]string)
	for _, s := range symbols {
		up := strings.ToUpper(strings.TrimSpace(s))
		if up == "" || strings.Contains(up, "-USD") {
			continue
		}
		if _, _, ok := market.ParseFXPair(up); ok {
			continue
		}
		if _, seen := want[up]; seen {
			continue
		}
		want[up] = p.class(up)
	}
	if len(want) == 0 {
		return nil, nil
	}

	found, missing, err := p.watchlist(ctx, want)
	if err != nil {
		return nil, err
	}

	// Fallback: symbols defaulted to stocks that came back missing may be ETFs
	// or indices under the wrong class — retry with etf then index.
	var retry []string
	for _, s := range missing {
		if want[s] == "stocks" {
			retry = append(retry, s)
		}
	}
	for _, c := range []string{"etf", "index"} {
		if len(retry) == 0 {
			break
		}
		f, miss, err := p.batchByClass(ctx, retry, c)
		if err != nil {
			// fall back gracefully: leave the rest unresolved.
			break
		}
		for s, it := range f {
			found[s] = it
			p.setClass(s, c)
		}
		retry = miss
	}

	// Preserve request order for stable output.
	order := make([]string, 0, len(want))
	for _, s := range sortedKeys(want) {
		if _, ok := found[s]; ok {
			order = append(order, s)
		}
	}

	out := make([]market.Quote, 0, len(order))
	for _, sym := range order {
		it := found[sym]
		prevClose, _ := numFromRaw(it.PreviousClose)
		open, _ := numFromRaw(it.Opening)
		out = append(out, market.Quote{
			Symbol:      sym,
			Name:        cleanName(it.CompanyName),
			Class:       toAssetClass(it.AssetClass),
			Price:       httpx.NumOr0(it.LastSalePrice),
			Change:      httpx.NumOr0(it.NetChange),
			ChangePct:   httpx.NumOr0(it.PercentageChange),
			PrevClose:   prevClose,
			Open:        open,
			Volume:      httpx.NumOr0(it.Volume),
			MarketState: marketState(it.MarketStatus),
			Time:        parseTime(it.LastTradeDateTime),
			Source:      p.Name(),
		})
	}
	return out, nil
}
