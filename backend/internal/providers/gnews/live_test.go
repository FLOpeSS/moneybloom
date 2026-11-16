//go:build live

package gnews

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

	for _, c := range []market.Country{
		{Code: "BR", Name: "Brazil"},
		{Code: "JP", Name: "Japan"},
		{Code: "DE", Name: "Germany"},
	} {
		items, err := p.CountryLocalNews(ctx, c, 3)
		if err != nil {
			t.Fatalf("local news %s: %v", c.Code, err)
		}
		for i, it := range items {
			fmt.Printf("%s[%d] %s — %s (%s)\n", c.Code, i, it.Title, it.Publisher, it.Published.Format("2006-01-02"))
		}
	}
}
