//go:build live

package currencyapi

import (
	"context"
	"fmt"
	"testing"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

func TestLive(t *testing.T) {
	ctx := context.Background()
	p := New(httpx.New())

	rates, err := p.Rates(ctx, "USD")
	if err != nil {
		t.Fatalf("rates: %v", err)
	}
	fmt.Printf("CURRENCYAPI RATES USD count=%d date=%s\n", len(rates.Rates), rates.Date)

	qs, err := p.Quotes(ctx, []string{"USD-NGN"})
	if err != nil {
		t.Fatalf("quote: %v", err)
	}
	for _, q := range qs {
		fmt.Printf("CURRENCYAPI QUOTE %s price=%.4f prev=%.4f\n", q.Symbol, q.Price, q.PrevClose)
	}

	c, err := p.Chart(ctx, "USD-ARS", market.Range1M)
	if err != nil {
		t.Fatalf("chart: %v", err)
	}
	fmt.Printf("CURRENCYAPI CHART USD-ARS 1m bars=%d interval=%s\n", len(c.Candles), c.Interval)
}
