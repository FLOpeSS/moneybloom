package market

import "testing"

func TestCountryAt(t *testing.T) {
	for _, c := range []struct {
		name     string
		lat, lon float64
		want     string
	}{
		{"Mississippi wildfire (was mis-tagged MX by bbox)", 31.3, -89.3, "US"},
		{"Brasília", -15.8, -47.9, "BR"},
		{"Mexico City", 19.43, -99.13, "MX"},
		{"Kyiv", 50.45, 30.52, "UA"},
		{"Mid-Atlantic ocean", 30, -40, ""},
		{"Lesotho inside South Africa", -29.5, 28.2, "LS"},
		{"Johannesburg", -26.2, 28.05, "ZA"},
	} {
		if got := CountryAt(c.lat, c.lon); got != c.want {
			t.Errorf("%s: CountryAt(%v,%v) = %q, want %q", c.name, c.lat, c.lon, got, c.want)
		}
	}
}
