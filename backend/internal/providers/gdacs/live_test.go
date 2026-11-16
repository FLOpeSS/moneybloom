//go:build live

package gdacs

import (
	"context"
	"fmt"
	"testing"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

func TestLive(t *testing.T) {
	p := New(httpx.New())
	for _, c := range []market.Country{
		{ISO3: "BRA", Name: "Brazil"},
		{ISO3: "PHL", Name: "Philippines"},
	} {
		hs, err := p.Hazards(context.Background(), c, market.BBox{})
		if err != nil {
			t.Fatalf("%s hazards: %v", c.ISO3, err)
		}
		fmt.Printf("COUNT gdacs(%s)=%d\n", c.ISO3, len(hs))
		for _, h := range hs {
			fmt.Printf("  %s %s %s | %s | %s\n", h.Kind, h.Alert, h.Time.Format("2006-01-02"), h.Title, h.URL)
		}
	}
}
