package nasdaq

import (
	"context"
	"net/url"
	"strings"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

type earningsRow struct {
	Time        string `json:"time"`
	Symbol      string `json:"symbol"`
	Name        string `json:"name"`
	MarketCap   string `json:"marketCap"`
	EPSForecast string `json:"epsForecast"`
}

func (p *Provider) Earnings(ctx context.Context, date string) ([]market.EarningsEvent, error) {
	u := p.apiURL("/api/calendar/earnings?") + "date=" + url.QueryEscape(date)

	var data struct {
		Rows []earningsRow `json:"rows"`
	}
	if err := p.getData(ctx, u, &data); err != nil {
		return nil, err
	}

	out := make([]market.EarningsEvent, 0, len(data.Rows))
	for _, r := range data.Rows {
		out = append(out, market.EarningsEvent{
			Symbol:      strings.ToUpper(r.Symbol),
			Name:        r.Name,
			Date:        date,
			Time:        earningsTime(r.Time),
			EPSForecast: httpx.NumPtr(r.EPSForecast),
			MarketCap:   httpx.NumOr0(r.MarketCap),
		})
	}
	return out, nil
}

func earningsTime(t string) string {
	switch t {
	case "time-pre-market":
		return "pre"
	case "time-after-hours":
		return "post"
	default:
		return ""
	}
}
