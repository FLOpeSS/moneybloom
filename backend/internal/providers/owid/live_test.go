//go:build live

package owid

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

	for _, id := range []string{
		market.IndDemocracy, market.IndPressFreedom, market.IndCorruption,
		market.IndHDI, market.IndRegime,
	} {
		latest, err := p.Latest(ctx, id)
		if err != nil {
			t.Fatalf("latest %s: %v", id, err)
		}
		if v, ok := latest["BR"]; ok {
			fmt.Printf("BR %-14s %6.3f  (%s)\n", id, v.Value, v.Date)
		} else {
			fmt.Printf("BR %-14s (no data)\n", id)
		}
	}
}
