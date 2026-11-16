//go:build live

package ioda

import (
	"context"
	"fmt"
	"testing"
	"time"

	"moneybloom/internal/httpx"
)

func TestLive(t *testing.T) {
	p := New(httpx.New())
	evs, err := p.Events(context.Background(), time.Now().Add(-30*24*time.Hour))
	if err != nil {
		t.Fatalf("ioda events: %v", err)
	}
	byKind := map[string]int{}
	for _, e := range evs {
		byKind[e.Kind]++
	}
	fmt.Printf("COUNT ioda total=%d\n", len(evs))
	for k, n := range byKind {
		fmt.Printf("  kind %-10s %d\n", k, n)
	}
	n := 3
	if len(evs) < n {
		n = len(evs)
	}
	for _, e := range evs[:n] {
		fmt.Printf("  %s | %s | %s | %s\n", e.Time.Format("2006-01-02 15:04"), e.Country, e.Title, e.URL)
	}
}
