package service

import (
	"testing"

	"moneybloom/internal/market"
)

func TestRankSearchPrefersListedAndCapsCrypto(t *testing.T) {
	in := []market.SearchResult{
		{Symbol: "MICRODUCK-USD", Name: "microduck", Class: market.Crypto},
		{Symbol: "MSFTX-USD", Name: "Microsoft xStock", Class: market.Crypto},
		{Symbol: "MU-USD", Name: "Micron Technology", Class: market.Crypto},
		{Symbol: "EQMU-USD", Name: "Micron Technology", Class: market.Crypto},
		{Symbol: "MSFT", Name: "Microsoft Corporation", Class: market.Stock},
		{Symbol: "MU", Name: "Micron Technology", Class: market.Stock},
	}
	out := rankSearch(in, "micro")
	if out[0].Symbol != "MSFT" || out[1].Symbol != "MU" {
		t.Fatalf("listed securities should lead, got %v, %v", out[0].Symbol, out[1].Symbol)
	}
	crypto := 0
	for _, r := range out {
		if r.Class == market.Crypto {
			crypto++
		}
	}
	if crypto != 3 {
		t.Fatalf("crypto should be capped at 3, got %d", crypto)
	}
}

func TestRankSearchExactCryptoTicker(t *testing.T) {
	in := []market.SearchResult{
		{Symbol: "BTCS", Name: "BTCS Inc", Class: market.Stock},
		{Symbol: "BTC-USD", Name: "Bitcoin", Class: market.Crypto},
	}
	out := rankSearch(in, "btc")
	if out[0].Symbol != "BTC-USD" {
		t.Fatalf("exact base ticker should win, got %s", out[0].Symbol)
	}
}
