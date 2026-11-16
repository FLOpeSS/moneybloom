package market

import (
	"context"
	"errors"
	"time"
)

// Capability interfaces. An adapter implements whichever it can; the service
// layer discovers them with type assertions and builds fallback chains.
// Every method must honour ctx cancellation and return quickly on ctx.Done().

type Named interface {
	// Name is a short lowercase id used in logs, health and the `source` field.
	Name() string
}

type QuoteProvider interface {
	Named
	// Quotes returns quotes for the given symbols. Missing symbols are simply
	// absent from the result (not an error). Implementations should batch.
	Quotes(ctx context.Context, symbols []string) ([]Quote, error)
}

type ChartProvider interface {
	Named
	Chart(ctx context.Context, symbol string, r Range) (*Chart, error)
}

type SearchProvider interface {
	Named
	Search(ctx context.Context, query string, limit int) ([]SearchResult, error)
}

type NewsProvider interface {
	Named
	// News for one symbol; symbol == "" means general market news.
	News(ctx context.Context, symbol string, limit int) ([]NewsItem, error)
}

type ProfileProvider interface {
	Named
	Profile(ctx context.Context, symbol string) (*Profile, error)
}

type FinancialsProvider interface {
	Named
	// annual=false means quarterly.
	Financials(ctx context.Context, symbol string, annual bool) (*Financials, error)
}

type MoversProvider interface {
	Named
	Movers(ctx context.Context) (*Movers, error)
}

type FilingsProvider interface {
	Named
	Filings(ctx context.Context, symbol string, limit int) ([]Filing, error)
}

type MacroProvider interface {
	Named
	// Series returns observations for a series id from `from` onwards.
	Series(ctx context.Context, id string, from time.Time) (*MacroSeries, error)
}

type YieldCurveProvider interface {
	Named
	YieldCurve(ctx context.Context) (*YieldCurve, error)
}

type FXProvider interface {
	Named
	Rates(ctx context.Context, base string) (*FXRates, error)
}

type CryptoProvider interface {
	Named
	CryptoMarkets(ctx context.Context, vsCurrency string, limit int) ([]CryptoAsset, error)
	// CryptoChart: id is the provider id (e.g. "bitcoin"); days in {1,7,30,90,180,365,"max"→0}.
	CryptoChart(ctx context.Context, id string, days int) (*Chart, error)
}

type CalendarProvider interface {
	Named
	// Earnings for a date (YYYY-MM-DD).
	Earnings(ctx context.Context, date string) ([]EarningsEvent, error)
}

type MarketStatusProvider interface {
	Named
	MarketStatus(ctx context.Context) (*MarketStatus, error)
}

// ErrNotFound means the provider understood the request but has no data
// for it (unknown symbol, no filings…). The service layer will try the next
// provider in the chain and, if all say NotFound, return HTTP 404.
var ErrNotFound = errors.New("not found")

// ErrUnsupported means the provider cannot serve this particular request
// (e.g. a crypto symbol given to an equities-only source). Treated like
// ErrNotFound for fallback purposes, but not cached as a negative result.
var ErrUnsupported = errors.New("unsupported")

// ErrRateLimited means the upstream throttled us; the service backs off.
var ErrRateLimited = errors.New("rate limited")
