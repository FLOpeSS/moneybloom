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

// IndicatorProvider serves annual country series for the indicator ids it
// supports (World Bank, Our World in Data…). The service merges all of them.
type IndicatorProvider interface {
	Named
	// CountryIndicators returns full history for every indicator id it
	// supports, for one ISO2 country code. Unsupported ids are omitted.
	CountryIndicators(ctx context.Context, code string) ([]Indicator, error)
	// Latest returns, for one indicator id, the latest non-empty value for
	// every country, keyed by ISO2 code. Unknown id → ErrUnsupported.
	Latest(ctx context.Context, indicatorID string) (map[string]LatestValue, error)
}

// EconomyProvider is an IndicatorProvider that also owns the country list (World Bank).
type EconomyProvider interface {
	IndicatorProvider
	// Countries lists real countries (no regional aggregates).
	Countries(ctx context.Context) ([]Country, error)
}

// PolicyRateProvider serves central-bank policy rates (BIS).
type PolicyRateProvider interface {
	Named
	// PolicyRate returns the monthly policy-rate history for an ISO2 code
	// ("XM" = euro area). Unknown → ErrNotFound.
	PolicyRate(ctx context.Context, code string) (*Indicator, error)
	// PolicyRates returns the latest policy rate for every covered economy.
	PolicyRates(ctx context.Context) (map[string]LatestValue, error)
}

// CountryProfileProvider serves a country fact sheet (Wikidata/Wikipedia).
type CountryProfileProvider interface {
	Named
	CountryProfile(ctx context.Context, c Country) (*CountryProfile, error)
}

// AdvisoryProvider serves travel advisories for every country, keyed by ISO2.
type AdvisoryProvider interface {
	Named
	Advisories(ctx context.Context) (map[string]TravelAdvisory, error)
}

// HazardProvider serves recent natural-hazard events for one country.
// bbox is the country's bounding box (from CountryBBox; may be zero).
type HazardProvider interface {
	Named
	Hazards(ctx context.Context, c Country, bbox BBox) ([]Hazard, error)
}

// CountryNewsProvider serves recent news about one country.
type CountryNewsProvider interface {
	Named
	CountryNews(ctx context.Context, c Country, limit int) ([]NewsItem, error)
}

// EventFeedProvider serves recent located events for the whole world.
// since bounds how far back to look; providers may return less.
type EventFeedProvider interface {
	Named
	Events(ctx context.Context, since time.Time) ([]GeoEvent, error)
}

// SanctionsProvider serves the sanctions list, indexed by country.
type SanctionsProvider interface {
	Named
	// SanctionsByCountry returns a summary per ISO2 country.
	SanctionsByCountry(ctx context.Context) (map[string]*CountrySanctions, error)
	// SearchSanctions finds designations whose name (or alias) matches q.
	SearchSanctions(ctx context.Context, q string, limit int) ([]SanctionEntry, error)
}

// AirTrafficProvider serves live aircraft positions inside a bounding box.
type AirTrafficProvider interface {
	Named
	AirTraffic(ctx context.Context, bbox BBox) (*AirTraffic, error)
}

// LocalNewsProvider serves news from the country's own-language edition.
type LocalNewsProvider interface {
	Named
	CountryLocalNews(ctx context.Context, c Country, limit int) ([]NewsItem, error)
}

// NewsSearchProvider serves news for a free-text query.
type NewsSearchProvider interface {
	Named
	SearchNews(ctx context.Context, q string, limit int) ([]NewsItem, error)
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
