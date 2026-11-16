package market

// CountryCurrency maps ISO2 country code → ISO 4217 currency for every
// country the World Bank Countries() call returns, plus the euro area "XM".
// Dollarised/euroised economies map to the currency they actually use
// (e.g. EC, PA, SV → USD; ME, XK → EUR).
var CountryCurrency = map[string]string{
	"TW": "TWD",
	"AD": "EUR", "AE": "AED", "AF": "AFN", "AG": "XCD", "AL": "ALL",
	"AM": "AMD", "AO": "AOA", "AR": "ARS", "AS": "USD", "AT": "EUR",
	"AU": "AUD", "AW": "AWG", "AZ": "AZN", "BA": "BAM", "BB": "BBD",
	"BD": "BDT", "BE": "EUR", "BF": "XOF", "BG": "BGN", "BH": "BHD",
	"BI": "BIF", "BJ": "XOF", "BM": "BMD", "BN": "BND", "BO": "BOB",
	"BR": "BRL", "BS": "BSD", "BT": "BTN", "BW": "BWP", "BY": "BYN",
	"BZ": "BZD", "CA": "CAD", "CD": "CDF", "CF": "XAF", "CG": "XAF",
	"CH": "CHF", "CI": "XOF", "CL": "CLP", "CM": "XAF", "CN": "CNY",
	"CO": "COP", "CR": "CRC", "CU": "CUP", "CV": "CVE", "CW": "ANG",
	"CY": "EUR", "CZ": "CZK", "DE": "EUR", "DJ": "DJF", "DK": "DKK",
	"DM": "XCD", "DO": "DOP", "DZ": "DZD", "EC": "USD", "EE": "EUR",
	"EG": "EGP", "ER": "ERN", "ES": "EUR", "ET": "ETB", "FI": "EUR",
	"FJ": "FJD", "FM": "USD", "FO": "DKK", "FR": "EUR", "GA": "XAF",
	"GB": "GBP", "GD": "XCD", "GE": "GEL", "GH": "GHS", "GI": "GIP",
	"GL": "DKK", "GM": "GMD", "GN": "GNF", "GQ": "XAF", "GR": "EUR",
	"GT": "GTQ", "GU": "USD", "GW": "XOF", "GY": "GYD", "HK": "HKD",
	"HN": "HNL", "HR": "EUR", "HT": "HTG", "HU": "HUF", "ID": "IDR",
	"IE": "EUR", "IL": "ILS", "IM": "GBP", "IN": "INR", "IQ": "IQD",
	"IR": "IRR", "IS": "ISK", "IT": "EUR", "JG": "GBP", "JM": "JMD",
	"JO": "JOD", "JP": "JPY", "KE": "KES", "KG": "KGS", "KH": "KHR",
	"KI": "AUD", "KM": "KMF", "KN": "XCD", "KP": "KPW", "KR": "KRW",
	"KW": "KWD", "KY": "KYD", "KZ": "KZT", "LA": "LAK", "LB": "LBP",
	"LC": "XCD", "LI": "CHF", "LK": "LKR", "LR": "LRD", "LS": "LSL",
	"LT": "EUR", "LU": "EUR", "LV": "EUR", "LY": "LYD", "MA": "MAD",
	"MC": "EUR", "MD": "MDL", "ME": "EUR", "MF": "EUR", "MG": "MGA",
	"MH": "USD", "MK": "MKD", "ML": "XOF", "MM": "MMK", "MN": "MNT",
	"MO": "MOP", "MP": "USD", "MR": "MRU", "MT": "EUR", "MU": "MUR",
	"MV": "MVR", "MW": "MWK", "MX": "MXN", "MY": "MYR", "MZ": "MZN",
	"NA": "NAD", "NC": "XPF", "NE": "XOF", "NG": "NGN", "NI": "NIO",
	"NL": "EUR", "NO": "NOK", "NP": "NPR", "NR": "AUD", "NZ": "NZD",
	"OM": "OMR", "PA": "USD", "PE": "PEN", "PF": "XPF", "PG": "PGK",
	"PH": "PHP", "PK": "PKR", "PL": "PLN", "PR": "USD", "PS": "ILS",
	"PT": "EUR", "PW": "USD", "PY": "PYG", "QA": "QAR", "RO": "RON",
	"RS": "RSD", "RU": "RUB", "RW": "RWF", "SA": "SAR", "SB": "SBD",
	"SC": "SCR", "SD": "SDG", "SE": "SEK", "SG": "SGD", "SI": "EUR",
	"SK": "EUR", "SL": "SLE", "SM": "EUR", "SN": "XOF", "SO": "SOS",
	"SR": "SRD", "SS": "SSP", "ST": "STN", "SV": "USD", "SX": "ANG",
	"SY": "SYP", "SZ": "SZL", "TC": "USD", "TD": "XAF", "TG": "XOF",
	"TH": "THB", "TJ": "TJS", "TL": "USD", "TM": "TMT", "TN": "TND",
	"TO": "TOP", "TR": "TRY", "TT": "TTD", "TV": "AUD", "TZ": "TZS",
	"UA": "UAH", "UG": "UGX", "US": "USD", "UY": "UYU", "UZ": "UZS",
	"VC": "XCD", "VE": "VES", "VG": "USD", "VI": "USD", "VN": "VND",
	"VU": "VUV", "WS": "WST", "XK": "EUR", "XM": "EUR", "YE": "YER",
	"ZA": "ZAR", "ZM": "ZMW", "ZW": "ZWL",
}

// CountryETF maps ISO2 country code → a liquid US-listed single-country ETF.
// "XM" is the euro area.
var CountryETF = map[string]string{
	"BR": "EWZ", "MX": "EWW", "CA": "EWC", "CL": "ECH", "PE": "EPU",
	"AR": "ARGT", "GB": "EWU", "DE": "EWG", "FR": "EWQ", "IT": "EWI",
	"ES": "EWP", "NL": "EWN", "CH": "EWL", "SE": "EWD", "NO": "NORW",
	"DK": "EDEN", "FI": "EFNL", "BE": "EWK", "AT": "EWO", "IE": "EIRL",
	"PL": "EPOL", "GR": "GREK", "TR": "TUR", "ZA": "EZA", "IL": "EIS",
	"SA": "KSA", "AE": "UAE", "QA": "QAT", "IN": "INDA", "CN": "MCHI",
	"HK": "EWH", "TW": "EWT", "KR": "EWY", "JP": "EWJ", "SG": "EWS",
	"MY": "EWM", "TH": "THD", "ID": "EIDO", "PH": "EPHE", "VN": "VNM",
	"AU": "EWA", "NZ": "ENZL", "US": "SPY", "XM": "EZU",
}
