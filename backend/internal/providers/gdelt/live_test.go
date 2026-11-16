//go:build live

package gdelt

import (
	"context"
	"fmt"
	"testing"
	"time"

	"moneybloom/internal/httpx"
)

func TestLive(t *testing.T) {
	p := New(httpx.New())
	since := time.Now().Add(-30 * 24 * time.Hour)
	evs, err := p.Events(context.Background(), since)
	if err != nil {
		t.Fatalf("gdelt events: %v", err)
	}
	byKind := map[string]int{}
	for _, e := range evs {
		byKind[e.Kind]++
	}
	fmt.Printf("COUNT gdelt total=%d\n", len(evs))
	for k, n := range byKind {
		fmt.Printf("  kind %-10s %d\n", k, n)
	}
	n := 3
	if len(evs) < n {
		n = len(evs)
	}
	for _, e := range evs[:n] {
		fmt.Printf("  %s | %s | %s | %s\n", e.Time.Format("2006-01-02 15:04"), e.Kind, e.Title, e.URL)
	}
}
