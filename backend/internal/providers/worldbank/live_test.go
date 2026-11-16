//go:build live

package worldbank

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

	t.Run("Countries", func(t *testing.T) {
		cs, err := p.Countries(ctx)
		if err != nil {
			t.Fatalf("countries: %v", err)
		}
		fmt.Printf("COUNT countries=%d\n", len(cs))
	})

	t.Run("BrazilIndicators", func(t *testing.T) {
		inds, err := p.CountryIndicators(ctx, "BR")
		if err != nil {
			t.Fatalf("country indicators: %v", err)
		}
		for _, ind := range inds {
			var last market.MacroPoint
			if n := len(ind.Points); n > 0 {
				last = ind.Points[n-1]
			}
			if ind.ID == market.IndGDPGrowth || ind.ID == market.IndInflation {
				fmt.Printf("BR %s latest=%s %.4g (%d points)\n", ind.ID, last.Date, last.Value, len(ind.Points))
			}
		}
		fmt.Printf("COUNT brazil indicators=%d\n", len(inds))
	})

	t.Run("LatestGDP", func(t *testing.T) {
		m, err := p.Latest(ctx, market.IndGDP)
		if err != nil {
			t.Fatalf("latest gdp: %v", err)
		}
		fmt.Printf("COUNT latest(gdp)=%d\n", len(m))
		if v, ok := m["BR"]; ok {
			fmt.Printf("BR latest gdp=%s %.2f\n", v.Date, v.Value)
		}
	})
}
