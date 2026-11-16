package market

import "testing"

func TestCountryCodeByName(t *testing.T) {
	for in, want := range map[string]string{
		"Brazil": "BR", "Korea, Rep.": "KR", "South Korea": "KR", "Côte d'Ivoire": "CI",
		"Türkiye": "TR", "United States": "US", "USA": "US", "Russian Federation": "RU",
		"Democratic Republic of the Congo": "CD", "The Gambia": "GM", "Iran, Islamic Rep.": "IR", "Atlantis": "",
		"Cote d Ivoire": "CI", "Region: Crimea": "UA", "Tanzania, United Republic of": "TZ", "Moldova, Republic of": "MD",
		"Virgin Islands, British": "VG", "Micronesia, Federated States of": "FM",
	} {
		if got := CountryCodeByName(in); got != want {
			t.Errorf("CountryCodeByName(%q) = %q, want %q", in, got, want)
		}
	}
	if _, ok := CountryCentroid["BR"]; !ok {
		t.Error("missing centroid for BR")
	}
	if _, ok := CountryCentroid["SG"]; !ok {
		t.Error("missing centroid for SG (small-country fallback)")
	}
}
