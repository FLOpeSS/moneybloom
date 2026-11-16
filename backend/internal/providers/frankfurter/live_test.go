//go:build live

package frankfurter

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

	qs, err := p.Quotes(ctx, []string{"USD-BRL"})
	if err != nil {
		t.Fatalf("quote: %v", err)
	}
	for _, q := range qs {
		fmt.Printf("FRANKFURTER QUOTE %s price=%.4f change=%.4f%% prev=%.4f date=%s\n",
			q.Symbol, q.Price, q.ChangePct, q.PrevClose, q.Time.Format("2006-01-02"))
	}

	c, err := p.Chart(ctx, "USD-BRL", market.Range1Y)
	if err != nil {
		t.Fatalf("chart: %v", err)
	}
	fmt.Printf("FRANKFURTER CHART USD-BRL 1y bars=%d interval=%s\n", len(c.Candles), c.Interval)
}
