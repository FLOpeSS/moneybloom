package market

import "testing"

func TestParseFXPair(t *testing.T) {
	cases := []struct {
		in          string
		base, quote string
		ok          bool
	}{
		{"USD-BRL", "USD", "BRL", true},
		{"usd/brl", "USD", "BRL", true},
		{"USDBRL", "USD", "BRL", true},
		{"EURUSD=X", "EUR", "USD", true},
		{"NGN-ZAR", "NGN", "ZAR", true},
		{"XAU-USD", "", "", false},
		{"USD-XDR", "", "", false},
		{"BTC-USD", "", "", false},
		{"USD-USD", "", "", false},
		{"AAPL", "", "", false},
	}
	for _, c := range cases {
		b, q, ok := ParseFXPair(c.in)
		if ok != c.ok || b != c.base || q != c.quote {
			t.Errorf("ParseFXPair(%q) = %q %q %v", c.in, b, q, ok)
		}
	}
}

func TestIsFiat(t *testing.T) {
	if !IsFiat("usd") || !IsFiat("BRL") || !IsFiat("NGN") {
		t.Error("fiat codes should be recognised")
	}
	for _, code := range []string{"XAU", "XAG", "XDR", "BTC", "XTS", "XXX"} {
		if IsFiat(code) {
			t.Errorf("IsFiat(%q) = true, want false", code)
		}
	}
}
