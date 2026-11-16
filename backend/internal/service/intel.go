package service

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"

	"moneybloom/internal/cache"
	"moneybloom/internal/market"
)

var (
	pProfile    = cache.Policy{Fresh: 24 * time.Hour, Stale: 7 * 24 * time.Hour}
	pAdvisories = cache.Policy{Fresh: 6 * time.Hour, Stale: 48 * time.Hour}
	pAlerts     = cache.Policy{Fresh: 15 * time.Minute, Stale: 2 * time.Hour}
	pCtryNews   = cache.Policy{Fresh: 10 * time.Minute, Stale: 2 * time.Hour}
)

// CountryProfile is the country fact sheet (Wikidata + Wikipedia).
func (s *Service) CountryProfile(ctx context.Context, code string) (*market.CountryProfile, error) {
	code = norm(code)
	return cache.Get(ctx, s.c, "profile-ctry:"+code, pProfile, func(ctx context.Context) (*market.CountryProfile, error) {
		c, err := s.country(ctx, code)
		if err != nil {
			return nil, err
		}
		prof, err := chain(ctx, s, "country-profile", s.ctryProfile, func(ctx context.Context, p market.CountryProfileProvider) (*market.CountryProfile, error) {
			return p.CountryProfile(ctx, c)
		})
		if err == nil {
			prof.FetchedAt = time.Now().UTC()
		}
		return prof, err
	})
}

// Advisories returns every country's travel advisory, keyed by ISO2.
func (s *Service) Advisories(ctx context.Context) (map[string]market.TravelAdvisory, error) {
	return cache.Get(ctx, s.c, "advisories", pAdvisories, func(ctx context.Context) (map[string]market.TravelAdvisory, error) {
		return chain(ctx, s, "advisories", s.advisory, func(ctx context.Context, p market.AdvisoryProvider) (map[string]market.TravelAdvisory, error) {
			return p.Advisories(ctx)
		})
	})
}

// CountryAlerts merges the travel advisory with hazards from every source.
// Each source is optional: a failing one is skipped, not fatal.
func (s *Service) CountryAlerts(ctx context.Context, code string) (*market.CountryAlerts, error) {
	code = norm(code)
	return cache.Get(ctx, s.c, "alerts:"+code, pAlerts, func(ctx context.Context) (*market.CountryAlerts, error) {
		c, err := s.country(ctx, code)
		if err != nil {
			return nil, err
		}
		out := &market.CountryAlerts{Hazards: []market.Hazard{}, FetchedAt: time.Now().UTC()}
		var mu sync.Mutex
		var wg sync.WaitGroup
		wg.Add(1)
		go func() {
			defer wg.Done()
			if adv, err := s.Advisories(ctx); err == nil {
				if a, ok := adv[code]; ok {
					mu.Lock()
					out.Advisory = &a
					mu.Unlock()
				}
			}
		}()
		bbox := market.CountryBBox[code]
		for _, p := range s.hazards {
			wg.Add(1)
			go func() {
				defer wg.Done()
				start := time.Now()
				hs, err := p.Hazards(ctx, c, bbox)
				s.health.record(p.Name(), time.Since(start), err)
				if err != nil {
					return
				}
				mu.Lock()
				out.Hazards = append(out.Hazards, hs...)
				mu.Unlock()
			}()
		}
		wg.Wait()
		sort.SliceStable(out.Hazards, func(i, j int) bool { return out.Hazards[i].Time.After(out.Hazards[j].Time) })
		if len(out.Hazards) > 40 {
			out.Hazards = out.Hazards[:40]
		}
		return out, nil
	})
}

// CountryNews is recent news about a country — English by default, or the
// country's own-language edition when local is true.
func (s *Service) CountryNews(ctx context.Context, code string, limit int, local bool) ([]market.NewsItem, error) {
	code = norm(code)
	key := fmt.Sprintf("ctrynews:%s:%d:%t", code, limit, local)
	return cache.Get(ctx, s.c, key, pCtryNews, func(ctx context.Context) ([]market.NewsItem, error) {
		c, err := s.country(ctx, code)
		if err != nil {
			return nil, err
		}
		if local {
			return chain(ctx, s, "country-local-news", s.localNews, func(ctx context.Context, p market.LocalNewsProvider) ([]market.NewsItem, error) {
				return p.CountryLocalNews(ctx, c, limit)
			})
		}
		return chain(ctx, s, "country-news", s.ctryNews, func(ctx context.Context, p market.CountryNewsProvider) ([]market.NewsItem, error) {
			return p.CountryNews(ctx, c, limit)
		})
	})
}
