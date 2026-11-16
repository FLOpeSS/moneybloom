package market

import "strings"

// accentFold folds the Latin accents that appear in country names
// ("Côte d'Ivoire", "Türkiye", "São Tomé") to ASCII.
var accentFold = strings.NewReplacer(
	"á", "a", "à", "a", "â", "a", "ä", "a", "ã", "a", "å", "a",
	"é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i",
	"ó", "o", "ò", "o", "ô", "o", "ö", "o", "õ", "o", "ø", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u",
	"ç", "c", "ñ", "n", "ý", "y", "ÿ", "y", "’", "'", "‘", "'",
)

// NormCountryName lower-cases, folds accents, drops "." and "," and collapses
// spaces, so "Korea, Rep." and "korea rep" compare equal.
func NormCountryName(s string) string {
	s = accentFold.Replace(strings.ToLower(strings.TrimSpace(s)))
	s = strings.NewReplacer(".", "", ",", " ").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

// CountryCodeByName resolves a country name in any common English form
// (Natural Earth, World Bank, everyday aliases) to ISO2. "" when unknown.
// A leading "the " is ignored.
func CountryCodeByName(name string) string {
	n := NormCountryName(strings.TrimPrefix(strings.TrimSpace(name), "Region: "))
	for _, cand := range []string{n, strings.TrimPrefix(n, "the ")} {
		if c, ok := countryNames[cand]; ok {
			return c
		}
		if c, ok := extraCountryNames[cand]; ok {
			return c
		}
	}
	// "Tanzania, United Republic of", "Moldova, Republic of" → the part before the comma.
	if i := strings.IndexByte(name, ','); i > 0 {
		head := NormCountryName(name[:i])
		if c, ok := countryNames[head]; ok {
			return c
		}
		if c, ok := extraCountryNames[head]; ok {
			return c
		}
	}
	return ""
}

// extraCountryNames covers spellings used by sanctions lists and news feeds
// that neither Natural Earth nor the World Bank use.
var extraCountryNames = map[string]string{
	"cote d ivoire":                  "CI",
	"crimea":                         "UA",
	"virgin islands british":         "VG",
	"british virgin islands":         "VG",
	"sint maarten":                   "SX",
	"palestinian":                    "PS",
	"palestinian territories":        "PS",
	"occupied palestinian territory": "PS",
	"korea dprk":                     "KP",
	"micronesia":                     "FM",
	"tanzania":                       "TZ",
	"moldova":                        "MD",
}
