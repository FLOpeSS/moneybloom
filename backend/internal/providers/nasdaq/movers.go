package nasdaq

import (
	"context"
	"sort"
	"strings"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

type moverRow struct {
	Symbol         string `json:"symbol"`
	Name           string `json:"name"`
	LastSalePrice  string `json:"lastSalePrice"`
	LastSaleChange string `json:"lastSaleChange"`
	Change         string `json:"change"`
}

type moverGroup struct {
	DataAsOf           string `json:"dataAsOf"`
	LastTradeTimestamp string `json:"lastTradeTimestamp"`
	Table              struct {
		Rows []moverRow `json:"rows"`
	} `json:"table"`
}

func (p *Provider) Movers(ctx context.Context) (*market.Movers, error) {
	u := p.apiURL("/api/marketmovers?assetclass=stocks&exchangestatus=currentMarket&limit=50")

	// data.STOCKS is keyed by mover category.
	var data map[string]map[string]moverGroup
	if err := p.getData(ctx, u, &data); err != nil {
		return nil, err
	}
	stocks := data["STOCKS"]

	m := &market.Movers{Source: p.Name()}
	// The all-market advanced/declined tables are capped at 20 rows and are
	// mostly penny stocks; the Nasdaq-100 table is live and liquid. Merge both
	// and rank, so the lists stay useful at any time of day.
	n100 := moverQuotes(stocks["Nasdaq100Movers"], p.Name())
	var up, down []market.Quote
	for _, q := range n100 {
		if q.ChangePct > 0 {
			up = append(up, q)
		} else if q.ChangePct < 0 {
			down = append(down, q)
		}
	}
	m.Gainers = rankMovers(append(up, moverQuotes(stocks["MostAdvanced"], p.Name())...), true)
	m.Losers = rankMovers(append(down, moverQuotes(stocks["MostDeclined"], p.Name())...), false)
	m.MostActive = filterMovers(moverQuotes(stocks["MostActiveByShareVolume"], p.Name()))

	for _, k := range []string{"Nasdaq100Movers", "MostActiveByShareVolume", "MostAdvanced"} {
		if g, ok := stocks[k]; ok && g.DataAsOf != "" {
			m.AsOf = g.DataAsOf
			break
		}
	}
	return m, nil
}

// moverQuotes maps a mover table to quotes. For advanced/declined the Change
// column is a percentage; for most-active it is share volume.
func moverQuotes(g moverGroup, source string) []market.Quote {
	rows := g.Table.Rows
	out := make([]market.Quote, 0, len(rows))
	for _, r := range rows {
		q := market.Quote{
			Symbol: strings.ToUpper(r.Symbol),
			Name:   cleanName(r.Name),
			Class:  market.Stock,
			Price:  httpx.NumOr0(r.LastSalePrice),
			Change: httpx.NumOr0(r.LastSaleChange),
			Source: source,
		}
		if strings.HasSuffix(r.Change, "%") {
			q.ChangePct = httpx.NumOr0(r.Change)
		} else {
			q.Volume = httpx.NumOr0(r.Change)
		}
		out = append(out, q)
	}
	return out
}

// filterMovers drops penny stocks, warrants and units, keeping the top 20.
func filterMovers(qs []market.Quote) []market.Quote {
	out := qs[:0]
	for _, q := range qs {
		if !isJunkMover(q) {
			out = append(out, q)
		}
	}
	if len(out) > 20 {
		out = out[:20]
	}
	return out
}

// rankMovers dedupes by symbol, filters junk and sorts by % change.
func rankMovers(qs []market.Quote, desc bool) []market.Quote {
	seen := map[string]bool{}
	out := make([]market.Quote, 0, len(qs))
	for _, q := range qs {
		if seen[q.Symbol] || isJunkMover(q) {
			continue
		}
		if (desc && q.ChangePct <= 0) || (!desc && q.ChangePct >= 0) {
			continue
		}
		seen[q.Symbol] = true
		out = append(out, q)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if desc {
			return out[i].ChangePct > out[j].ChangePct
		}
		return out[i].ChangePct < out[j].ChangePct
	})
	if len(out) > 20 {
		out = out[:20]
	}
	return out
}
