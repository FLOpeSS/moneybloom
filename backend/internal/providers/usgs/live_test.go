//go:build live

package usgs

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
		{Code: "JP", Name: "Japan"},
		{Code: "CL", Name: "Chile"},
	} {
		bbox := market.CountryBBox[c.Code]
		hs, err := p.Hazards(context.Background(), c, bbox)
		if err != nil {
			t.Fatalf("%s quakes: %v", c.Code, err)
		}
		fmt.Printf("COUNT usgs(%s)=%d\n", c.Code, len(hs))
		for _, h := range hs {
			fmt.Printf("  M%.1f %s | %s | %s\n", h.Magnitude, h.Time.Format("2006-01-02"), h.Title, h.URL)
		}
	}
}
