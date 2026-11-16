// Package service is the only thing HTTP handlers talk to. It routes each
// request through a priority-ordered chain of providers that implement the
// capability, caches results, and records per-provider health.
package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"moneybloom/internal/cache"
	"moneybloom/internal/market"
)

// Cache policies per data kind: {fresh, stale-while-revalidate window}.
var (
	pQuote    = cache.Policy{Fresh: 2 * time.Second, Stale: 30 * time.Second}
	pIntraday = cache.Policy{Fresh: 30 * time.Second, Stale: 5 * time.Minute}
	pDaily    = cache.Policy{Fresh: 10 * time.Minute, Stale: 6 * time.Hour}
	pSearch   = cache.Policy{Fresh: 6 * time.Hour, Stale: 24 * time.Hour}
	pNews     = cache.Policy{Fresh: 2 * time.Minute, Stale: 30 * time.Minute}
	pSlow     = cache.Policy{Fresh: 6 * time.Hour, Stale: 48 * time.Hour} // profiles, financials
	pMovers   = cache.Policy{Fresh: 20 * time.Second, Stale: 5 * time.Minute}
	pFilings  = cache.Policy{Fresh: 15 * time.Minute, Stale: 12 * time.Hour}
	pMacro    = cache.Policy{Fresh: 1 * time.Hour, Stale: 24 * time.Hour}
	pFX       = cache.Policy{Fresh: 5 * time.Minute, Stale: 2 * time.Hour}
	pCrypto   = cache.Policy{Fresh: 20 * time.Second, Stale: 5 * time.Minute}
	pCalendar = cache.Policy{Fresh: 30 * time.Minute, Stale: 12 * time.Hour}
	pStatus   = cache.Policy{Fresh: 30 * time.Second, Stale: 5 * time.Minute}
)

type Service struct {
	c *cache.Cache

	quotes     []market.QuoteProvider
	charts     []market.ChartProvider
	search     []market.SearchProvider
	news       []market.NewsProvider
	profiles   []market.ProfileProvider
	financials []market.FinancialsProvider
	movers     []market.MoversProvider
	filings    []market.FilingsProvider
	macro      []market.MacroProvider
	curve      []market.YieldCurveProvider
	fx         []market.FXProvider
	crypto     []market.CryptoProvider
	calendar   []market.CalendarProvider
	status     []market.MarketStatusProvider
	economy    []market.EconomyProvider
	indicators []market.IndicatorProvider
	policy     []market.PolicyRateProvider

	eventFeeds []market.EventFeedProvider
	sanctions  []market.SanctionsProvider
	air        []market.AirTrafficProvider
	localNews  []market.LocalNewsProvider
	newsSearch []market.NewsSearchProvider

	ctryProfile []market.CountryProfileProvider
	advisory    []market.AdvisoryProvider
	hazards     []market.HazardProvider
	ctryNews    []market.CountryNewsProvider

	health *healthBook

	fetchMu sync.Mutex
	fetched map[string]time.Time // symbol → last upstream quote fetch
}

// minRefresh is the shortest interval at which a source is re-asked for the
// same symbol's quote. CoinGecko's free tier allows ~30 calls/min in total,
// while the live stream polls every 3s.
var minRefresh = map[string]time.Duration{
	"coingecko":    20 * time.Second,
	"alphavantage": 10 * time.Minute,
	"frankfurter":  5 * time.Minute, // daily reference rates
	"currencyapi":  5 * time.Minute,
}

func (s *Service) fetchedAt(sym string) time.Time {
	s.fetchMu.Lock()
	defer s.fetchMu.Unlock()
	return s.fetched[sym]
}

func (s *Service) markFetched(sym string) {
	s.fetchMu.Lock()
	s.fetched[sym] = time.Now()
	s.fetchMu.Unlock()
}

// New wires providers in priority order: earlier providers are tried first.
// A nil provider (disabled, e.g. missing API key) is skipped.
func New(c *cache.Cache, providers ...market.Named) *Service {
	s := &Service{c: c, health: newHealthBook(), fetched: map[string]time.Time{}}
	for _, p := range providers {
		if p == nil || isNilInterface(p) {
			continue
		}
		s.health.register(p.Name())
		if v, ok := p.(market.QuoteProvider); ok {
			s.quotes = append(s.quotes, v)
		}
		if v, ok := p.(market.ChartProvider); ok {
			s.charts = append(s.charts, v)
		}
		if v, ok := p.(market.SearchProvider); ok {
			s.search = append(s.search, v)
		}
		if v, ok := p.(market.NewsProvider); ok {
			s.news = append(s.news, v)
		}
		if v, ok := p.(market.ProfileProvider); ok {
			s.profiles = append(s.profiles, v)
		}
		if v, ok := p.(market.FinancialsProvider); ok {
			s.financials = append(s.financials, v)
		}
		if v, ok := p.(market.MoversProvider); ok {
			s.movers = append(s.movers, v)
		}
		if v, ok := p.(market.FilingsProvider); ok {
			s.filings = append(s.filings, v)
		}
		if v, ok := p.(market.MacroProvider); ok {
			s.macro = append(s.macro, v)
		}
		if v, ok := p.(market.YieldCurveProvider); ok {
			s.curve = append(s.curve, v)
		}
		if v, ok := p.(market.FXProvider); ok {
			s.fx = append(s.fx, v)
		}
		if v, ok := p.(market.CryptoProvider); ok {
			s.crypto = append(s.crypto, v)
		}
		if v, ok := p.(market.CalendarProvider); ok {
			s.calendar = append(s.calendar, v)
		}
		if v, ok := p.(market.MarketStatusProvider); ok {
			s.status = append(s.status, v)
		}
		if v, ok := p.(market.EconomyProvider); ok {
			s.economy = append(s.economy, v)
		}
		if v, ok := p.(market.IndicatorProvider); ok {
			s.indicators = append(s.indicators, v)
		}
		if v, ok := p.(market.EventFeedProvider); ok {
			s.eventFeeds = append(s.eventFeeds, v)
		}
		if v, ok := p.(market.SanctionsProvider); ok {
			s.sanctions = append(s.sanctions, v)
		}
		if v, ok := p.(market.AirTrafficProvider); ok {
			s.air = append(s.air, v)
		}
		if v, ok := p.(market.LocalNewsProvider); ok {
			s.localNews = append(s.localNews, v)
		}
		if v, ok := p.(market.NewsSearchProvider); ok {
			s.newsSearch = append(s.newsSearch, v)
		}
		if v, ok := p.(market.PolicyRateProvider); ok {
			s.policy = append(s.policy, v)
		}
		if v, ok := p.(market.CountryProfileProvider); ok {
			s.ctryProfile = append(s.ctryProfile, v)
		}
		if v, ok := p.(market.AdvisoryProvider); ok {
			s.advisory = append(s.advisory, v)
		}
		if v, ok := p.(market.HazardProvider); ok {
			s.hazards = append(s.hazards, v)
		}
		if v, ok := p.(market.CountryNewsProvider); ok {
			s.ctryNews = append(s.ctryNews, v)
		}
	}
	return s
}

// chain runs fn over providers in order until one succeeds.
func chain[P market.Named, T any](ctx context.Context, s *Service, op string, ps []P, fn func(context.Context, P) (T, error)) (T, error) {
	var zero T
	if len(ps) == 0 {
		return zero, fmt.Errorf("%s: no provider configured: %w", op, market.ErrUnsupported)
	}
	var lastErr error
	allNotFound := true
	for _, p := range ps {
		if s.health.coolingDown(p.Name()) {
			continue
		}
		start := time.Now()
		v, err := fn(ctx, p)
		s.health.record(p.Name(), time.Since(start), err)
		if err == nil {
			return v, nil
		}
		if ctx.Err() != nil {
			return zero, ctx.Err()
		}
		if !errors.Is(err, market.ErrNotFound) && !errors.Is(err, market.ErrUnsupported) {
			allNotFound = false
			slog.Warn("provider failed", "op", op, "provider", p.Name(), "err", err)
		}
		lastErr = err
	}
	if lastErr == nil {
		return zero, fmt.Errorf("%s: all providers cooling down", op)
	}
	if allNotFound {
		return zero, market.ErrNotFound
	}
	return zero, lastErr
}

func norm(sym string) string { return strings.ToUpper(strings.TrimSpace(sym)) }

// Quotes returns quotes for symbols, served from per-symbol cache where fresh.
// Only missing/stale symbols hit upstream, in one batched call.
func (s *Service) Quotes(ctx context.Context, symbols []string) ([]market.Quote, error) {
	syms := dedupe(symbols)
	out := make([]market.Quote, 0, len(syms))
	var need []string
	for _, sym := range syms {
		if q, ok := cache.Peek[market.Quote](s.c, "q:"+sym); ok && time.Since(q.Time) < pQuote.Fresh+pQuote.Stale {
			out = append(out, q)
		} else {
			need = append(need, sym)
		}
	}
	if len(need) > 0 {
		fresh, err := s.FetchQuotes(ctx, need)
		if err != nil && len(out) == 0 {
			return nil, err
		}
		out = append(out, fresh...)
	}
	return orderLike(out, syms), nil
}

// FetchQuotes always goes upstream (used by the stream poller) and stores
// each result in the per-symbol cache.
func (s *Service) FetchQuotes(ctx context.Context, symbols []string) ([]market.Quote, error) {
	syms := dedupe(symbols)
	if len(syms) == 0 {
		return nil, nil
	}
	var got []market.Quote
	// Rate-limited sources are not re-asked for a symbol until their minimum
	// refresh interval has passed; the cached quote is reused instead.
	remaining := syms[:0:0]
	for _, sym := range syms {
		if q, ok := cache.Peek[market.Quote](s.c, "q:"+sym); ok {
			if d := minRefresh[q.Source]; d > 0 && time.Since(s.fetchedAt(sym)) < d {
				got = append(got, q)
				continue
			}
		}
		remaining = append(remaining, sym)
	}
	fetchedNow := len(got)
	var lastErr error
	for _, p := range s.quotes {
		if len(remaining) == 0 {
			break
		}
		if s.health.coolingDown(p.Name()) {
			continue
		}
		start := time.Now()
		qs, err := p.Quotes(ctx, remaining)
		s.health.record(p.Name(), time.Since(start), err)
		if err != nil {
			lastErr = err
			continue
		}
		got = append(got, qs...)
		have := map[string]bool{}
		for _, q := range qs {
			have[norm(q.Symbol)] = true
		}
		remaining = slices.DeleteFunc(remaining, func(x string) bool { return have[x] })
	}
	for i := fetchedNow; i < len(got); i++ {
		q := &got[i]
		q.Symbol = norm(q.Symbol)
		if q.Time.IsZero() {
			q.Time = time.Now()
		}
		cache.Set(s.c, "q:"+q.Symbol, pQuote, *q)
		s.markFetched(q.Symbol)
	}
	if len(got) == 0 && lastErr != nil {
		return nil, lastErr
	}
	return got, nil
}

func (s *Service) Chart(ctx context.Context, symbol string, r market.Range) (*market.Chart, error) {
	symbol = norm(symbol)
	p := pDaily
	if r == market.Range1D || r == market.Range5D {
		p = pIntraday
	}
	return cache.Get(ctx, s.c, "chart:"+symbol+":"+string(r), p, func(ctx context.Context) (*market.Chart, error) {
		return chain(ctx, s, "chart", s.charts, func(ctx context.Context, pr market.ChartProvider) (*market.Chart, error) {
			return pr.Chart(ctx, symbol, r)
		})
	})
}

func (s *Service) Search(ctx context.Context, q string, limit int) ([]market.SearchResult, error) {
	q = strings.TrimSpace(q)
	key := fmt.Sprintf("search:%s:%d", strings.ToLower(q), limit)
	return cache.Get(ctx, s.c, key, pSearch, func(ctx context.Context) ([]market.SearchResult, error) {
		// Search merges all providers (deduped by symbol) rather than falling back,
		// so crypto and equities appear together.
		var mu sync.Mutex
		var all []market.SearchResult
		var wg sync.WaitGroup
		for _, p := range s.search {
			wg.Add(1)
			go func() {
				defer wg.Done()
				start := time.Now()
				rs, err := p.Search(ctx, q, limit)
				s.health.record(p.Name(), time.Since(start), err)
				if err == nil {
					mu.Lock()
					all = append(all, rs...)
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		seen := map[string]bool{}
		out := all[:0]
		for _, r := range all {
			k := norm(r.Symbol) + "|" + string(r.Class)
			if seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, r)
		}
		out = rankSearch(out, q)
		if len(out) > limit {
			out = out[:limit]
		}
		return out, nil
	})
}

func (s *Service) News(ctx context.Context, symbol string, limit int) ([]market.NewsItem, error) {
	symbol = norm(symbol)
	key := fmt.Sprintf("news:%s:%d", symbol, limit)
	return cache.Get(ctx, s.c, key, pNews, func(ctx context.Context) ([]market.NewsItem, error) {
		return chain(ctx, s, "news", s.news, func(ctx context.Context, p market.NewsProvider) ([]market.NewsItem, error) {
			return p.News(ctx, symbol, limit)
		})
	})
}

func (s *Service) Profile(ctx context.Context, symbol string) (*market.Profile, error) {
	symbol = norm(symbol)
	return cache.Get(ctx, s.c, "profile:"+symbol, pSlow, func(ctx context.Context) (*market.Profile, error) {
		return chain(ctx, s, "profile", s.profiles, func(ctx context.Context, p market.ProfileProvider) (*market.Profile, error) {
			return p.Profile(ctx, symbol)
		})
	})
}

func (s *Service) Financials(ctx context.Context, symbol string, annual bool) (*market.Financials, error) {
	symbol = norm(symbol)
	key := fmt.Sprintf("fin:%s:%t", symbol, annual)
	return cache.Get(ctx, s.c, key, pSlow, func(ctx context.Context) (*market.Financials, error) {
		return chain(ctx, s, "financials", s.financials, func(ctx context.Context, p market.FinancialsProvider) (*market.Financials, error) {
			return p.Financials(ctx, symbol, annual)
		})
	})
}

func (s *Service) Movers(ctx context.Context) (*market.Movers, error) {
	return cache.Get(ctx, s.c, "movers", pMovers, func(ctx context.Context) (*market.Movers, error) {
		return chain(ctx, s, "movers", s.movers, func(ctx context.Context, p market.MoversProvider) (*market.Movers, error) {
			return p.Movers(ctx)
		})
	})
}

func (s *Service) Filings(ctx context.Context, symbol string, limit int) ([]market.Filing, error) {
	symbol = norm(symbol)
	key := fmt.Sprintf("filings:%s:%d", symbol, limit)
	return cache.Get(ctx, s.c, key, pFilings, func(ctx context.Context) ([]market.Filing, error) {
		return chain(ctx, s, "filings", s.filings, func(ctx context.Context, p market.FilingsProvider) ([]market.Filing, error) {
			return p.Filings(ctx, symbol, limit)
		})
	})
}

func (s *Service) Macro(ctx context.Context, id string, from time.Time) (*market.MacroSeries, error) {
	id = norm(id)
	key := "macro:" + id + ":" + from.Format("2006-01-02")
	return cache.Get(ctx, s.c, key, pMacro, func(ctx context.Context) (*market.MacroSeries, error) {
		return chain(ctx, s, "macro", s.macro, func(ctx context.Context, p market.MacroProvider) (*market.MacroSeries, error) {
			return p.Series(ctx, id, from)
		})
	})
}

func (s *Service) YieldCurve(ctx context.Context) (*market.YieldCurve, error) {
	return cache.Get(ctx, s.c, "yieldcurve", pMacro, func(ctx context.Context) (*market.YieldCurve, error) {
		return chain(ctx, s, "yieldcurve", s.curve, func(ctx context.Context, p market.YieldCurveProvider) (*market.YieldCurve, error) {
			return p.YieldCurve(ctx)
		})
	})
}

func (s *Service) FX(ctx context.Context, base string) (*market.FXRates, error) {
	base = norm(base)
	return cache.Get(ctx, s.c, "fx:"+base, pFX, func(ctx context.Context) (*market.FXRates, error) {
		// Merge every FX source: earlier providers (ECB reference rates) win
		// on overlap, later ones add the currencies the first lacks.
		var merged *market.FXRates
		var lastErr error
		for _, p := range s.fx {
			start := time.Now()
			r, err := p.Rates(ctx, base)
			s.health.record(p.Name(), time.Since(start), err)
			if err != nil {
				lastErr = err
				continue
			}
			if merged == nil {
				c := *r
				c.Rates = maps.Clone(r.Rates)
				c.Prev = maps.Clone(r.Prev)
				if c.Prev == nil {
					c.Prev = map[string]float64{}
				}
				merged = &c
				continue
			}
			for k, v := range r.Rates {
				if _, ok := merged.Rates[k]; !ok {
					merged.Rates[k] = v
					if pv, ok := r.Prev[k]; ok {
						merged.Prev[k] = pv
					}
				}
			}
		}
		if merged == nil {
			if lastErr == nil {
				lastErr = market.ErrUnsupported
			}
			return nil, lastErr
		}
		return merged, nil
	})
}

func (s *Service) CryptoMarkets(ctx context.Context, vs string, limit int) ([]market.CryptoAsset, error) {
	vs = strings.ToLower(vs)
	key := fmt.Sprintf("crypto:%s:%d", vs, limit)
	return cache.Get(ctx, s.c, key, pCrypto, func(ctx context.Context) ([]market.CryptoAsset, error) {
		return chain(ctx, s, "crypto", s.crypto, func(ctx context.Context, p market.CryptoProvider) ([]market.CryptoAsset, error) {
			return p.CryptoMarkets(ctx, vs, limit)
		})
	})
}

func (s *Service) CryptoChart(ctx context.Context, id string, days int) (*market.Chart, error) {
	id = strings.ToLower(strings.TrimSpace(id))
	key := fmt.Sprintf("cchart:%s:%d", id, days)
	p := pDaily
	if days > 0 && days <= 7 {
		p = pIntraday
	}
	return cache.Get(ctx, s.c, key, p, func(ctx context.Context) (*market.Chart, error) {
		return chain(ctx, s, "cryptochart", s.crypto, func(ctx context.Context, pr market.CryptoProvider) (*market.Chart, error) {
			return pr.CryptoChart(ctx, id, days)
		})
	})
}

func (s *Service) Earnings(ctx context.Context, date string) ([]market.EarningsEvent, error) {
	return cache.Get(ctx, s.c, "earn:"+date, pCalendar, func(ctx context.Context) ([]market.EarningsEvent, error) {
		return chain(ctx, s, "earnings", s.calendar, func(ctx context.Context, p market.CalendarProvider) ([]market.EarningsEvent, error) {
			return p.Earnings(ctx, date)
		})
	})
}

func (s *Service) MarketStatus(ctx context.Context) (*market.MarketStatus, error) {
	return cache.Get(ctx, s.c, "mktstatus", pStatus, func(ctx context.Context) (*market.MarketStatus, error) {
		return chain(ctx, s, "status", s.status, func(ctx context.Context, p market.MarketStatusProvider) (*market.MarketStatus, error) {
			return p.MarketStatus(ctx)
		})
	})
}

// Health is a snapshot for the status bar.
func (s *Service) Health() []ProviderHealth { return s.health.snapshot() }

// CacheEntries reports cache size.
func (s *Service) CacheEntries() int { return s.c.Len() }

func dedupe(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, x := range in {
		x = norm(x)
		if x == "" || seen[x] {
			continue
		}
		seen[x] = true
		out = append(out, x)
	}
	return out
}

func orderLike(qs []market.Quote, order []string) []market.Quote {
	idx := map[string]int{}
	for i, s := range order {
		idx[s] = i
	}
	slices.SortStableFunc(qs, func(a, b market.Quote) int { return idx[norm(a.Symbol)] - idx[norm(b.Symbol)] })
	return qs
}

// rankSearch orders by match quality (exact ticker, ticker prefix, name
// prefix, other), then prefers listed securities over crypto. A coin ranks
// high only on an exact ticker match ("btc" → BTC-USD). Crypto is capped at maxCrypto results — coin search is noisy
// (tokenised stocks, memecoins) and must not crowd out equities.
func rankSearch(rs []market.SearchResult, q string) []market.SearchResult {
	const maxCrypto = 3
	strip := strings.NewReplacer("-", "", "/", "", " ", "")
	uq := strip.Replace(norm(q))
	score := func(r market.SearchResult) int {
		s := norm(r.Symbol)
		if r.Class == market.Crypto {
			s = strings.TrimSuffix(s, "-USD")
		}
		s = strip.Replace(s)
		tier := 3
		switch {
		case s == uq:
			tier = 0
		case strings.HasPrefix(s, uq):
			tier = 1
		case strings.HasPrefix(strings.ToUpper(r.Name), uq):
			tier = 2
		}
		cls := 0
		if r.Class == market.Crypto {
			cls = 1
			if tier > 0 {
				tier = 3 // only an exact coin ticker outranks listed securities
			}
		}
		return tier*2 + cls
	}
	slices.SortStableFunc(rs, func(a, b market.SearchResult) int { return score(a) - score(b) })
	out := rs[:0]
	crypto := 0
	for _, r := range rs {
		if r.Class == market.Crypto {
			if crypto >= maxCrypto {
				continue
			}
			crypto++
		}
		out = append(out, r)
	}
	return out
}

func isNilInterface(v any) bool {
	rv := reflect.ValueOf(v)
	return rv.Kind() == reflect.Pointer && rv.IsNil()
}
