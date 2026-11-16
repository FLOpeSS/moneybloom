package nasdaq

import (
	"testing"

	"moneybloom/internal/market"
)

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{
		"Apple Inc. Common Stock":             "Apple Inc.",
		"Alphabet Inc. Class A Common Stock":  "Alphabet Inc. Class A",
		"State Street SPDR S&P 500 ETF Trust": "State Street SPDR S&P 500 ETF Trust",
	} {
		if got := cleanName(in); got != want {
			t.Errorf("cleanName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTidyStats(t *testing.T) {
	got := tidyStats([]market.KeyValue{
		{Label: "Today's High/Low", Value: "N/A"},
		{Label: "Share Volume", Value: "3,160,124.250934"},
		{Label: "Market Cap", Value: "5,195,109,743,180"},
		{Label: "Sector", Value: "Technology"},
	})
	want := []market.KeyValue{
		{Label: "Share Volume", Value: "3,160,124"},
		{Label: "Market Cap", Value: "$5.20T"},
		{Label: "Sector", Value: "Technology"},
	}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("row %d: got %v want %v", i, got[i], want[i])
		}
	}
}

func TestIsJunkMover(t *testing.T) {
	if !isJunkMover(market.Quote{Price: 0.02, Name: "BuzzFeed"}) {
		t.Error("penny stock should be junk")
	}
	if !isJunkMover(market.Quote{Price: 12, Name: "Foo Acquisition Corp Warrant"}) {
		t.Error("warrant should be junk")
	}
	if isJunkMover(market.Quote{Price: 28.5, Name: "Windward Bio Group"}) {
		t.Error("normal stock flagged")
	}
}
