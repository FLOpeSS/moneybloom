package nasdaq

import (
	"context"

	"moneybloom/internal/market"
)

func (p *Provider) MarketStatus(ctx context.Context) (*market.MarketStatus, error) {
	var data struct {
		MarketIndicator   string `json:"marketIndicator"`
		UIMarketIndicator string `json:"uiMarketIndicator"`
		MarketCountDown   string `json:"marketCountDown"`
	}
	if err := p.getData(ctx, p.apiURL("/api/market-info"), &data); err != nil {
		return nil, err
	}

	label := data.UIMarketIndicator
	if label == "" {
		label = data.MarketIndicator
	}
	return &market.MarketStatus{
		State:     marketState(data.MarketIndicator),
		Label:     label,
		Countdown: data.MarketCountDown,
		Source:    p.Name(),
	}, nil
}
