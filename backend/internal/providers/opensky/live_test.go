//go:build live

package opensky

import (
	"context"
	"fmt"
	"testing"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

func TestLive(t *testing.T) {
	p := New(httpx.New())
	// Brazil bounding box.
	bbox := market.BBox{MinLon: -73.99, MinLat: -33.77, MaxLon: -34.73, MaxLat: 5.24}
	at, err := p.AirTraffic(context.Background(), bbox)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Printf("COUNT aircraft(Brazil)=%d\n", at.Count)
	fmt.Println("TOP origins:")
	for i, o := range at.ByOrigin {
		if i >= 10 {
			break
		}
		fmt.Printf("  %s %d\n", o.Name, o.Count)
	}
}
