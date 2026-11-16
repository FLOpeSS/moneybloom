//go:build live

package gdacs

import (
	"context"
	"fmt"
	"sort"
	"testing"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

func TestLiveFeed(t *testing.T) {
	p := New(httpx.New())
	evs, err := p.Events(context.Background(), time.Now().UTC().AddDate(0, 0, -30))
	if err != nil {
		t.Logf("ERROR gdacs events: %v", err)
		return
	}
	reportEvents(t, "gdacs", evs)
}

func reportEvents(t *testing.T, name string, evs []market.GeoEvent) {
	counts := map[string]int{}
	for _, e := range evs {
		counts[e.Kind]++
	}
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fmt.Printf("COUNT %s events=%d\n", name, len(evs))
	for _, k := range keys {
		fmt.Printf("  kind %s=%d\n", k, counts[k])
	}
	for i, e := range evs {
		if i >= 3 {
			break
		}
		fmt.Printf("  %s %s %s %s | %s\n", e.ID, e.Kind, e.Time.Format("2006-01-02"), e.Country, e.Title)
	}
}
