// Package market holds the provider-neutral domain types every adapter maps
// into and every HTTP handler serialises out. JSON tags are the wire contract
// with the frontend (see frontend/src/api/types.ts) — change both together.
package market

import "time"

// AssetClass mirrors the classes the UI distinguishes.
type AssetClass string

const (
	Stock  AssetClass = "stock"
	ETF    AssetClass = "etf"
	Index  AssetClass = "index"
	Crypto AssetClass = "crypto"
	FX     AssetClass = "fx"
)

// Quote is a point-in-time snapshot of one instrument.
// All prices are plain floats in the instrument's currency; providers must
// strip "$", ",", "%" and similar formatting before filling them.
type Quote struct {
	Symbol      string     `json:"symbol"`
	Name        string     `json:"name"`
	Class       AssetClass `json:"class"`
	Price       float64    `json:"price"`
	Change      float64    `json:"change"`
	ChangePct   float64    `json:"changePct"` // percent, e.g. 0.36 means +0.36%
	PrevClose   float64    `json:"prevClose,omitempty"`
	Open        float64    `json:"open,omitempty"`
	High        float64    `json:"high,omitempty"`
	Low         float64    `json:"low,omitempty"`
	Volume      float64    `json:"volume,omitempty"`
	Bid         float64    `json:"bid,omitempty"`
	Ask         float64    `json:"ask,omitempty"`
	MarketCap   float64    `json:"marketCap,omitempty"`
	Currency    string     `json:"currency,omitempty"`
	MarketState string     `json:"marketState,omitempty"` // "pre", "regular", "post", "closed"
	Time        time.Time  `json:"time"`
	Source      string     `json:"source"`
}

// Candle is one OHLCV bar. Time is the bar open, UTC.
type Candle struct {
	Time   int64   `json:"t"` // unix seconds
	Open   float64 `json:"o"`
	High   float64 `json:"h"`
	Low    float64 `json:"l"`
	Close  float64 `json:"c"`
	Volume float64 `json:"v,omitempty"`
}

// Range is the chart window the UI asks for.
type Range string

const (
	Range1D  Range = "1d"
	Range5D  Range = "5d"
	Range1M  Range = "1m"
	Range6M  Range = "6m"
	RangeYTD Range = "ytd"
	Range1Y  Range = "1y"
	Range5Y  Range = "5y"
	RangeMax Range = "max"
)

// ValidRange reports whether r is one of the defined ranges.
func ValidRange(r Range) bool {
	switch r {
	case Range1D, Range5D, Range1M, Range6M, RangeYTD, Range1Y, Range5Y, RangeMax:
		return true
	}
	return false
}

type Chart struct {
	Symbol    string   `json:"symbol"`
	Range     Range    `json:"range"`
	Interval  string   `json:"interval"` // "1m", "5m", "1d", "1wk" …
	PrevClose float64  `json:"prevClose,omitempty"`
	Candles   []Candle `json:"candles"` // ascending by time
	Source    string   `json:"source"`
}

type SearchResult struct {
	Symbol   string     `json:"symbol"`
	Name     string     `json:"name"`
	Class    AssetClass `json:"class"`
	Exchange string     `json:"exchange,omitempty"`
	Source   string     `json:"source"`
}

type NewsItem struct {
	ID        string    `json:"id"` // stable: hash of URL is fine
	Title     string    `json:"title"`
	URL       string    `json:"url"` // absolute
	Publisher string    `json:"publisher"`
	Summary   string    `json:"summary,omitempty"`
	Symbols   []string  `json:"symbols,omitempty"` // upper-case tickers
	Published time.Time `json:"published"`
	Source    string    `json:"source"`
}

type Profile struct {
	Symbol      string `json:"symbol"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Sector      string `json:"sector,omitempty"`
	Industry    string `json:"industry,omitempty"`
	Exchange    string `json:"exchange,omitempty"`
	Website     string `json:"website,omitempty"`
	Employees   int    `json:"employees,omitempty"`
	Country     string `json:"country,omitempty"`
	// KeyStats are display-ready label/value pairs (e.g. "P/E Ratio": "34.1"),
	// ordered as the provider gives them.
	KeyStats []KeyValue `json:"keyStats,omitempty"`
	Source   string     `json:"source"`
}

type KeyValue struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Financials is a set of statements, each a table of line items × periods.
type Financials struct {
	Symbol     string      `json:"symbol"`
	Frequency  string      `json:"frequency"` // "annual" | "quarterly"
	Statements []Statement `json:"statements"`
	Source     string      `json:"source"`
}

type Statement struct {
	Kind    string    `json:"kind"`    // "income" | "balance" | "cashflow" | "ratios"
	Title   string    `json:"title"`   // display title
	Periods []string  `json:"periods"` // column headers, most recent first
	Rows    []StmtRow `json:"rows"`
}

type StmtRow struct {
	Label  string     `json:"label"`
	Values []*float64 `json:"values"` // aligned with Periods; nil = n/a. Units: raw (not thousands)
}

type Movers struct {
	Gainers    []Quote `json:"gainers"`
	Losers     []Quote `json:"losers"`
	MostActive []Quote `json:"mostActive"`
	AsOf       string  `json:"asOf,omitempty"`
	Source     string  `json:"source"`
}

type Filing struct {
	Form        string    `json:"form"` // "10-K", "8-K" …
	Filed       time.Time `json:"filed"`
	ReportDate  string    `json:"reportDate,omitempty"`
	Description string    `json:"description,omitempty"`
	URL         string    `json:"url"` // link to the primary document
	Accession   string    `json:"accession"`
}

type MacroPoint struct {
	Date  string  `json:"date"` // YYYY-MM-DD
	Value float64 `json:"value"`
}

type MacroSeries struct {
	ID     string       `json:"id"` // e.g. FRED series id "DGS10"
	Title  string       `json:"title"`
	Units  string       `json:"units,omitempty"`
	Points []MacroPoint `json:"points"` // ascending by date
	Source string       `json:"source"`
}

// YieldCurve is the US Treasury par yield curve for one date.
type YieldCurve struct {
	Date   string       `json:"date"`
	Points []CurvePoint `json:"points"` // ordered short → long tenor
	Source string       `json:"source"`
}

type CurvePoint struct {
	Tenor  string  `json:"tenor"`  // "1M", "3M", "2Y", "10Y", "30Y"
	Months int     `json:"months"` // for x-axis spacing
	Yield  float64 `json:"yield"`  // percent
}

type FXRates struct {
	Base  string             `json:"base"`
	Date  string             `json:"date"`
	Rates map[string]float64 `json:"rates"`
	// Prev holds the previous business day's rates when available, for change calc.
	Prev   map[string]float64 `json:"prev,omitempty"`
	Source string             `json:"source"`
}

type CryptoAsset struct {
	ID        string    `json:"id"` // provider id, e.g. "bitcoin"
	Symbol    string    `json:"symbol"`
	Name      string    `json:"name"`
	Price     float64   `json:"price"`
	ChangePct float64   `json:"changePct"` // 24h, percent
	MarketCap float64   `json:"marketCap"`
	Volume    float64   `json:"volume"` // 24h
	Rank      int       `json:"rank"`
	Image     string    `json:"image,omitempty"`
	Sparkline []float64 `json:"sparkline,omitempty"` // 7d hourly closes if provider gives them
}

type EarningsEvent struct {
	Symbol      string   `json:"symbol"`
	Name        string   `json:"name"`
	Date        string   `json:"date"`           // YYYY-MM-DD
	Time        string   `json:"time,omitempty"` // "pre", "post", "" unknown
	EPSForecast *float64 `json:"epsForecast,omitempty"`
	MarketCap   float64  `json:"marketCap,omitempty"`
}

type MarketStatus struct {
	State     string `json:"state"`     // "pre", "regular", "post", "closed"
	Label     string `json:"label"`     // display, e.g. "Pre-Market"
	Countdown string `json:"countdown"` // display, e.g. "Opens in 45m"
	Source    string `json:"source"`
}

// ---- economies ---------------------------------------------------------------

// Country is one economy. Code is ISO 3166-1 alpha-2 ("BR"); the euro area
// uses "XM" (BIS convention).
type Country struct {
	Code     string `json:"code"`
	ISO3     string `json:"iso3,omitempty"`
	Name     string `json:"name"`
	Region   string `json:"region,omitempty"` // World Bank region, e.g. "Latin America & Caribbean"
	Income   string `json:"income,omitempty"` // World Bank income level
	Capital  string `json:"capital,omitempty"`
	Currency string `json:"currency,omitempty"` // ISO 4217, e.g. "BRL"
	ETF      string `json:"etf,omitempty"`      // US-listed country ETF, e.g. "EWZ"
}

// IndicatorMeta describes one economic indicator MoneyBloom shows.
// IDs are MoneyBloom's own stable ids (see market.Indicators).
type IndicatorMeta struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Units    string `json:"units"`    // "%", "% of GDP", "US$", "people", "years", "index", "per km²", "per 100k"
	Freq     string `json:"freq"`     // "annual" | "monthly"
	Category string `json:"category"` // "economy" | "people" | "security" | "governance"
}

// Indicator is one indicator's history for one country. Points ascending;
// Date is "YYYY" (annual) or "YYYY-MM" (monthly).
type Indicator struct {
	IndicatorMeta
	Points []MacroPoint `json:"points"`
	Source string       `json:"source"`
}

type CountryEconomy struct {
	Country    Country     `json:"country"`
	Indicators []Indicator `json:"indicators"` // in market.Indicators order; empty series omitted
	FetchedAt  time.Time   `json:"fetchedAt,omitzero"`
}

// LatestValue is the most recent non-empty observation.
type LatestValue struct {
	Value float64 `json:"value"`
	Date  string  `json:"date"`
}

type EconomyRow struct {
	Country Country                `json:"country"`
	Values  map[string]LatestValue `json:"values"` // indicator id → latest
}

type WorldEconomies struct {
	Indicators []IndicatorMeta `json:"indicators"`
	Rows       []EconomyRow    `json:"rows"`
	// Partial is true when some columns could not be loaded; they are
	// retried soon (short cache) rather than hidden for hours.
	Partial   bool      `json:"partial,omitempty"`
	FetchedAt time.Time `json:"fetchedAt,omitzero"`
}

// Currency is an ISO 4217 fiat currency.
type Currency struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

// ---- country intelligence (OSINT dossier) -------------------------------------

type CountryRef struct {
	Code string `json:"code"` // ISO2
	Name string `json:"name"`
}

// CountryProfile is the reference "fact sheet" for a country (Wikidata +
// Wikipedia). Empty fields are simply unknown.
type CountryProfile struct {
	Code             string       `json:"code"`
	Name             string       `json:"name"`
	OfficialName     string       `json:"officialName,omitempty"`
	Summary          string       `json:"summary,omitempty"`      // Wikipedia lead, plain text
	WikipediaURL     string       `json:"wikipediaUrl,omitempty"` // https://en.wikipedia.org/wiki/…
	FlagURL          string       `json:"flagUrl,omitempty"`      // SVG on Wikimedia Commons
	Capital          string       `json:"capital,omitempty"`
	HeadOfState      string       `json:"headOfState,omitempty"`
	HeadOfGovernment string       `json:"headOfGovernment,omitempty"`
	Government       string       `json:"government,omitempty"` // e.g. "federal republic, presidential system"
	Population       int64        `json:"population,omitempty"`
	AreaKm2          float64      `json:"areaKm2,omitempty"`
	Languages        []string     `json:"languages,omitempty"`  // official languages
	Currencies       []string     `json:"currencies,omitempty"` // names
	CallingCode      string       `json:"callingCode,omitempty"`
	TLD              string       `json:"tld,omitempty"`
	DrivingSide      string       `json:"drivingSide,omitempty"` // "right" | "left"
	TimeZones        []string     `json:"timeZones,omitempty"`
	Borders          []CountryRef `json:"borders,omitempty"`
	Memberships      []string     `json:"memberships,omitempty"` // notable organisations only
	Lat              float64      `json:"lat,omitempty"`
	Lon              float64      `json:"lon,omitempty"`

	// Politics
	Legislature   string    `json:"legislature,omitempty"`
	RulingParties []string  `json:"rulingParties,omitempty"` // parties of the head of state / government
	LastElection  *Election `json:"lastElection,omitempty"`
	NextElection  *Election `json:"nextElection,omitempty"`

	Source    string    `json:"source"`
	FetchedAt time.Time `json:"fetchedAt,omitzero"`
}

// TravelAdvisory is a government travel advisory (US State Department).
type TravelAdvisory struct {
	Code    string    `json:"code"`  // ISO2
	Level   int       `json:"level"` // 1 normal precautions … 4 do not travel
	Title   string    `json:"title"`
	Summary string    `json:"summary,omitempty"` // plain text, first ~600 chars
	URL     string    `json:"url"`
	Updated time.Time `json:"updated,omitzero"`
	Source  string    `json:"source"`
}

// Hazard is a natural-hazard event (GDACS disasters, USGS earthquakes).
type Hazard struct {
	Kind      string    `json:"kind"` // "earthquake" | "flood" | "cyclone" | "drought" | "volcano" | "wildfire" | "tsunami" | "other"
	Title     string    `json:"title"`
	Alert     string    `json:"alert,omitempty"`     // GDACS "green" | "orange" | "red"
	Magnitude float64   `json:"magnitude,omitempty"` // earthquakes
	Time      time.Time `json:"time"`
	URL       string    `json:"url,omitempty"`
	Lat       float64   `json:"lat,omitempty"`
	Lon       float64   `json:"lon,omitempty"`
	Source    string    `json:"source"`
}

// CountryAlerts is the live situation picture for one country.
type CountryAlerts struct {
	Advisory  *TravelAdvisory `json:"advisory,omitempty"`
	Hazards   []Hazard        `json:"hazards"` // newest first
	FetchedAt time.Time       `json:"fetchedAt,omitzero"`
}

// BBox is a lon/lat bounding box.
type BBox struct {
	MinLon float64 `json:"minLon"`
	MinLat float64 `json:"minLat"`
	MaxLon float64 `json:"maxLon"`
	MaxLat float64 `json:"maxLat"`
}

// ---- live situation map, sanctions, air traffic, status ------------------------

// GeoEvent is a located event for the live situation map and the dossier.
type GeoEvent struct {
	ID        string    `json:"id"`   // source-prefixed, stable (e.g. "usgs:us7000abcd")
	Kind      string    `json:"kind"` // see EventKinds
	Title     string    `json:"title"`
	Time      time.Time `json:"time"`
	Lat       float64   `json:"lat"`
	Lon       float64   `json:"lon"`
	Country   string    `json:"country,omitempty"`   // ISO2 when known
	Severity  string    `json:"severity"`            // "low" | "medium" | "high"
	Magnitude float64   `json:"magnitude,omitempty"` // earthquakes
	URL       string    `json:"url,omitempty"`
	Source    string    `json:"source"`
	// Approx is true when the position is the country's representative point
	// (outages, outbreaks), not the exact location of the event.
	Approx bool `json:"approx,omitempty"`
	// Unverified marks machine-coded, news-derived signals (GDELT).
	Unverified bool `json:"unverified,omitempty"`
}

// EventKinds are the GeoEvent kinds, in legend order.
var EventKinds = []string{
	"conflict", "protest", "earthquake", "cyclone", "flood", "wildfire",
	"volcano", "drought", "tsunami", "outage", "outbreak", "other",
}

type SourceStatus struct {
	Name  string `json:"name"`
	OK    bool   `json:"ok"`
	Count int    `json:"count"`
	Error string `json:"error,omitempty"`
}

type EventFeed struct {
	Events    []GeoEvent     `json:"events"` // newest first
	Sources   []SourceStatus `json:"sources"`
	FetchedAt time.Time      `json:"fetchedAt"`
}

type SanctionEntry struct {
	ID        int      `json:"id"`
	Name      string   `json:"name"`
	Type      string   `json:"type"` // "entity" | "individual" | "vessel" | "aircraft"
	Programs  []string `json:"programs"`
	Remarks   string   `json:"remarks,omitempty"`   // trimmed
	Countries []string `json:"countries,omitempty"` // ISO2 from addresses / nationality
}

type NameCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type CountrySanctions struct {
	Country     string          `json:"country"`
	Total       int             `json:"total"`
	Entities    int             `json:"entities"`
	Individuals int             `json:"individuals"`
	Vessels     int             `json:"vessels"`
	Aircraft    int             `json:"aircraft"`
	Programs    []NameCount     `json:"programs"` // most designations first
	Sample      []SanctionEntry `json:"sample"`   // up to 50
	Source      string          `json:"source"`
	FetchedAt   time.Time       `json:"fetchedAt,omitzero"`
}

type Aircraft struct {
	ICAO24     string  `json:"icao24"`
	Callsign   string  `json:"callsign,omitempty"`
	Origin     string  `json:"origin"` // registration country name
	Lat        float64 `json:"lat"`
	Lon        float64 `json:"lon"`
	AltitudeM  float64 `json:"altitudeM,omitempty"`
	VelocityMS float64 `json:"velocityMs,omitempty"`
	Heading    float64 `json:"heading,omitempty"`
	OnGround   bool    `json:"onGround,omitempty"`
}

type AirTraffic struct {
	Country   string      `json:"country"`
	Count     int         `json:"count"`
	ByOrigin  []NameCount `json:"byOrigin"` // top registration countries
	Aircraft  []Aircraft  `json:"aircraft"` // up to 300
	Source    string      `json:"source"`
	FetchedAt time.Time   `json:"fetchedAt,omitzero"`
}

type Election struct {
	Name string `json:"name"`
	Date string `json:"date"` // YYYY-MM-DD (or YYYY-MM / YYYY when imprecise)
	URL  string `json:"url,omitempty"`
}

// CountryStatus is a compact digest for watchlist alerting.
type CountryStatus struct {
	Code          string    `json:"code"`
	AdvisoryLevel int       `json:"advisoryLevel,omitempty"`
	SevereHazards int       `json:"severeHazards"` // high-severity natural events, last 7 days
	Conflict24h   int       `json:"conflict24h"`   // conflict+protest signals, last 24 h
	OutageActive  bool      `json:"outageActive"`  // internet outage signal, last 24 h
	Outbreaks30d  int       `json:"outbreaks30d"`  // WHO outbreak notices, last 30 days
	FetchedAt     time.Time `json:"fetchedAt"`
}

type SearchResults struct {
	Query     string          `json:"query"`
	Countries []CountryRef    `json:"countries"`
	Sanctions []SanctionEntry `json:"sanctions"`
	Events    []GeoEvent      `json:"events"`
	News      []NewsItem      `json:"news"`
}
