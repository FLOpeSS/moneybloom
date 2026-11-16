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
