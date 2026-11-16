package market

// FIPSToISO2 maps the State Department's FIPS 10-4 category codes to ISO
// 3166-1 alpha-2. The feed uses FIPS, not ISO: Germany is "GM" (ISO "DE"),
// Austria "AU" (ISO "AT"), Australia "AS" (ISO "AU"), Spain "SP" (ISO "ES"),
// Japan "JA" (ISO "JP"), Russia "RS" (ISO "RU"), South Korea "KS" (ISO "KR"),
// Ukraine "UP" (ISO "UA"), etc. Every code observed in the feed is covered;
// the aggregate "French West Indies" (A3) is intentionally absent — its
// constituent territories (Guadeloupe, Martinique, Saint Martin, Saint
// Barthélemy) each have their own advisory.
var FIPSToISO2 = map[string]string{
	"A1": "BQ", // Bonaire
	"A2": "GF", // French Guiana
	"AA": "AW", // Aruba
	"AC": "AG", // Antigua and Barbuda
	"AE": "AE", // United Arab Emirates
	"AF": "AF", // Afghanistan
	"AG": "DZ", // Algeria
	"AJ": "AZ", // Azerbaijan
	"AL": "AL", // Albania
	"AM": "AM", // Armenia
	"AN": "AD", // Andorra
	"AO": "AO", // Angola
	"AR": "AR", // Argentina
	"AS": "AU", // Australia
	"AU": "AT", // Austria
	"AV": "AI", // Anguilla
	"AY": "AQ", // Antarctica
	"BA": "BH", // Bahrain
	"BB": "BB", // Barbados
	"BC": "BW", // Botswana
	"BD": "BM", // Bermuda
	"BE": "BE", // Belgium
	"BF": "BS", // The Bahamas
	"BG": "BD", // Bangladesh
	"BH": "BZ", // Belize
	"BK": "BA", // Bosnia and Herzegovina
	"BL": "BO", // Bolivia
	"BM": "MM", // Burma (Myanmar)
	"BN": "BJ", // Benin
	"BO": "BY", // Belarus
	"BP": "SB", // Solomon Islands
	"BR": "BR", // Brazil
	"BT": "BT", // Bhutan
	"BU": "BG", // Bulgaria
	"BX": "BN", // Brunei
	"BY": "BI", // Burundi
	"CA": "CA", // Canada
	"CB": "KH", // Cambodia
	"CD": "TD", // Chad
	"CE": "LK", // Sri Lanka
	"CF": "CG", // Republic of Congo
	"CG": "CD", // Democratic Republic of the Congo
	"CH": "CN", // China
	"CI": "CL", // Chile
	"CJ": "KY", // Cayman Islands
	"CM": "CM", // Cameroon
	"CN": "KM", // Comoros
	"CO": "CO", // Colombia
	"CS": "CR", // Costa Rica
	"CT": "CF", // Central African Republic
	"CU": "CU", // Cuba
	"CV": "CV", // Cabo Verde
	"CY": "CY", // Cyprus
	"DA": "DK", // Denmark
	"DJ": "DJ", // Djibouti
	"DO": "DM", // Dominica
	"DR": "DO", // Dominican Republic
	"EC": "EC", // Ecuador
	"EG": "EG", // Egypt
	"EI": "IE", // Ireland
	"EK": "GQ", // Equatorial Guinea
	"EN": "EE", // Estonia
	"ER": "ER", // Eritrea
	"ES": "SV", // El Salvador
	"ET": "ET", // Ethiopia
	"EZ": "CZ", // Czechia
	"FI": "FI", // Finland
	"FJ": "FJ", // Fiji
	"FM": "FM", // Federated States of Micronesia
	"FP": "PF", // French Polynesia
	"FR": "FR", // France
	"GA": "GM", // The Gambia
	"GB": "GA", // Gabon
	"GG": "GE", // Georgia
	"GH": "GH", // Ghana
	"GJ": "GD", // Grenada
	"GL": "GL", // Greenland
	"GM": "DE", // Germany
	"GP": "GP", // Guadeloupe
	"GR": "GR", // Greece
	"GT": "GT", // Guatemala
	"GV": "GN", // Guinea
	"GW": "GW", // Guinea-Bissau
	"GY": "GY", // Guyana
	"HA": "HT", // Haiti
	"HK": "HK", // Hong Kong
	"HO": "HN", // Honduras
	"HR": "HR", // Croatia
	"HU": "HU", // Hungary
	"IC": "IS", // Iceland
	"ID": "ID", // Indonesia
	"IN": "IN", // India
	"IR": "IR", // Iran
	"IS": "IL", // Israel
	"IT": "IT", // Italy
	"IV": "CI", // Côte d'Ivoire
	"IZ": "IQ", // Iraq
	"JA": "JP", // Japan
	"JM": "JM", // Jamaica
	"JO": "JO", // Jordan
	"KE": "KE", // Kenya
	"KG": "KG", // The Kyrgyz Republic
	"KN": "KP", // North Korea
	"KR": "KI", // Kiribati
	"KS": "KR", // South Korea
	"KU": "KW", // Kuwait
	"KV": "XK", // Kosovo
	"KZ": "KZ", // Kazakhstan
	"LA": "LA", // Laos
	"LE": "LB", // Lebanon
	"LG": "LV", // Latvia
	"LH": "LT", // Lithuania
	"LI": "LR", // Liberia
	"LO": "SK", // Slovakia
	"LS": "LI", // Liechtenstein
	"LT": "LS", // Lesotho
	"LU": "LU", // Luxembourg
	"LY": "LY", // Libya
	"MA": "MG", // Madagascar
	"MC": "MO", // Macau
	"MD": "MD", // Moldova
	"MF": "MF", // French Saint Martin
	"MG": "MN", // Mongolia
	"MH": "MS", // Montserrat
	"MI": "MW", // Malawi
	"MJ": "ME", // Montenegro
	"MK": "MK", // North Macedonia
	"ML": "ML", // Mali
	"MO": "MA", // Morocco
	"MP": "MU", // Mauritius
	"MQ": "MQ", // Martinique
	"MR": "MR", // Mauritania
	"MT": "MT", // Malta
	"MU": "OM", // Oman
	"MV": "MV", // Maldives
	"MX": "MX", // Mexico
	"MY": "MY", // Malaysia
	"MZ": "MZ", // Mozambique
	"NC": "NC", // New Caledonia
	"NG": "NE", // Niger
	"NH": "VU", // Vanuatu
	"NI": "NG", // Nigeria
	"NL": "NL", // Netherlands
	"NN": "SX", // Sint Maarten
	"NO": "NO", // Norway
	"NP": "NP", // Nepal
	"NR": "NR", // Nauru
	"NS": "SR", // Suriname
	"NT": "BL", // Saint Barthélemy
	"NU": "NI", // Nicaragua
	"NZ": "NZ", // New Zealand
	"OD": "SS", // South Sudan
	"PA": "PY", // Paraguay
	"PE": "PE", // Peru
	"PK": "PK", // Pakistan
	"PL": "PL", // Poland
	"PM": "PA", // Panama
	"PO": "PT", // Portugal
	"PP": "PG", // Papua New Guinea
	"PS": "PW", // Palau
	"QA": "QA", // Qatar
	"RI": "RS", // Serbia
	"RM": "MH", // Marshall Islands
	"RO": "RO", // Romania
	"RP": "PH", // Philippines
	"RS": "RU", // Russia
	"RW": "RW", // Rwanda
	"SA": "SA", // Saudi Arabia
	"SC": "KN", // Saint Kitts and Nevis
	"SE": "SC", // Seychelles
	"SF": "ZA", // South Africa
	"SG": "SN", // Senegal
	"SI": "SI", // Slovenia
	"SL": "SL", // Sierra Leone
	"SN": "SG", // Singapore
	"SO": "SO", // Somalia
	"SP": "ES", // Spain
	"SR": "CH", // Switzerland
	"ST": "LC", // Saint Lucia
	"SU": "SD", // Sudan
	"SW": "SE", // Sweden
	"SY": "SY", // Syria
	"TA": "TO", // Tonga (duplicate of TN)
	"TD": "TT", // Trinidad and Tobago
	"TH": "TH", // Thailand
	"TI": "TJ", // Tajikistan
	"TK": "TC", // Turks and Caicos Islands
	"TN": "TO", // Tonga
	"TO": "TG", // Togo
	"TP": "ST", // São Tomé and Príncipe
	"TS": "TN", // Tunisia
	"TT": "TL", // Timor-Leste
	"TU": "TR", // Turkey
	"TV": "TV", // Tuvalu
	"TW": "TW", // Taiwan
	"TX": "TM", // Turkmenistan
	"TZ": "TZ", // Tanzania
	"UC": "CW", // Curaçao
	"UG": "UG", // Uganda
	"UK": "GB", // United Kingdom
	"UP": "UA", // Ukraine
	"UV": "BF", // Burkina Faso
	"UY": "UY", // Uruguay
	"UZ": "UZ", // Uzbekistan
	"VC": "VC", // Saint Vincent and the Grenadines
	"VE": "VE", // Venezuela
	"VI": "VG", // British Virgin Islands
	"VM": "VN", // Vietnam
	"WA": "NA", // Namibia
	"WS": "WS", // Samoa
	"WZ": "SZ", // Eswatini
	"YM": "YE", // Yemen
	"ZA": "ZM", // Zambia
	"ZI": "ZW", // Zimbabwe

	// Codes absent from the State Dept feed (it does not advise on the US
	// itself) but used by GDELT. Note FIPS "SZ" is Switzerland, not Eswatini.
	"US": "US", // United States
	"SZ": "CH", // Switzerland
	"GZ": "PS", // Gaza Strip
	"WE": "PS", // West Bank
	"RB": "RS", // Serbia
	"JE": "JE", // Jersey
	"WI": "EH", // Western Sahara
	"VT": "VA", // Holy See (Vatican)
}
