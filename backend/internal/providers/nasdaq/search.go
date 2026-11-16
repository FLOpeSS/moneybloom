package nasdaq

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"moneybloom/internal/market"
)

type searchRow struct {
	Symbol   string `json:"symbol"`
	Name     string `json:"name"`
	Asset    string `json:"asset"`
	Exchange string `json:"exchange"`
}

func (p *Provider) Search(ctx context.Context, query string, limit int) ([]market.SearchResult, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, nil
	}
	u := p.apiURL("/api/autocomplete/slookup/"+strconv.Itoa(limit)+"?") + "search=" + url.QueryEscape(q)

	var rows []searchRow
	if err := p.getData(ctx, u, &rows); err != nil {
		return nil, err
	}
	out := make([]market.SearchResult, 0, len(rows))
	for _, r := range rows {
		if !isKnownAsset(r.Asset) {
			continue
		}
		sym := strings.ToUpper(r.Symbol)
		p.setClass(sym, classFromAsset(r.Asset))
		out = append(out, market.SearchResult{
			Symbol:   sym,
			Name:     cleanName(r.Name),
			Class:    toAssetClass(r.Asset),
			Exchange: r.Exchange,
			Source:   p.Name(),
		})
	}
	return out, nil
}

func isKnownAsset(asset string) bool {
	switch strings.ToUpper(asset) {
	case "STOCKS", "ETF", "INDEX":
		return true
	}
	return false
}
