//go:build live

package bis

import (
	"context"
	"fmt"
	"testing"

	"moneybloom/internal/httpx"
)

func TestLive(t *testing.T) {
	ctx := context.Background()
	p := New(httpx.New())

	t.Run("PolicyRateBR", func(t *testing.T) {
		ind, err := p.PolicyRate(ctx, "BR")
		if err != nil {
			t.Fatalf("policy rate BR: %v", err)
		}
		last := ind.Points[len(ind.Points)-1]
		fmt.Printf("BR policy rate last=%s %.4g (%d points)\n", last.Date, last.Value, len(ind.Points))
	})

	t.Run("PolicyRates", func(t *testing.T) {
		m, err := p.PolicyRates(ctx)
		if err != nil {
			t.Fatalf("policy rates: %v", err)
		}
		fmt.Printf("COUNT policy rates=%d\n", len(m))
		if v, ok := m["US"]; ok {
			fmt.Printf("US policy rate=%s %.4g\n", v.Date, v.Value)
		}
	})
}
