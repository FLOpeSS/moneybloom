//go:build live

package travel

import (
	"context"
	"fmt"
	"testing"

	"moneybloom/internal/httpx"
)

func TestLive(t *testing.T) {
	p := New(httpx.New())
	m, err := p.Advisories(context.Background())
	if err != nil {
		t.Fatalf("advisories: %v", err)
	}
	fmt.Printf("COUNT advisories=%d\n", len(m))
	for _, code := range []string{"BR", "DE", "UA"} {
		if a, ok := m[code]; ok {
			fmt.Printf("LEVEL %s=%d title=%q\n", code, a.Level, a.Title)
		} else {
			fmt.Printf("LEVEL %s=MISSING\n", code)
		}
	}
}
