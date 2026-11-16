package service

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"moneybloom/internal/cache"
	"moneybloom/internal/market"
)

// eventWindow is how far back every event feed is asked for. Requests for a
// shorter window are filtered from the same cached data.
const eventWindow = 30 * 24 * time.Hour

var (
	pEventFeed  = cache.Policy{Fresh: 5 * time.Minute, Stale: 2 * time.Hour}
	pSanctions  = cache.Policy{Fresh: 12 * time.Hour, Stale: 7 * 24 * time.Hour}
	pAirTraffic = cache.Policy{Fresh: 60 * time.Second, Stale: 10 * time.Minute}
	pSearch2    = cache.Policy{Fresh: 5 * time.Minute, Stale: 30 * time.Minute}
)

// feedEvents returns one provider's events (cached separately per provider so
// a slow source — NASA EONET takes ~10s — never delays the others).
func (s *Service) feedEvents(ctx context.Context, p market.EventFeedProvider) ([]market.GeoEvent, error) {
	return cache.Get(ctx, s.c, "events:"+p.Name(), pEventFeed, func(ctx context.Context) ([]market.GeoEvent, error) {
		start := time.Now()
		evs, err := p.Events(ctx, time.Now().Add(-eventWindow))
		s.health.record(p.Name(), time.Since(start), err)
		return evs, err
	})
}

// Events merges every event feed, newest first, filtered to events after
// since and (if kinds is non-empty) to those kinds. Each source's health is
// reported so the map can say "GDACS unavailable" instead of silently
// showing fewer points.
func (s *Service) Events(ctx context.Context, since time.Time, kinds []string) (*market.EventFeed, error) {
	type res struct {
		name string
		evs  []market.GeoEvent
		err  error
	}
	results := make([]res, len(s.eventFeeds))
	var wg sync.WaitGroup
	for i, p := range s.eventFeeds {
		wg.Add(1)
		go func() {
			defer wg.Done()
			evs, err := s.feedEvents(ctx, p)
			results[i] = res{p.Name(), evs, err}
		}()
	}
	wg.Wait()

	want := map[string]bool{}
	for _, k := range kinds {
		want[k] = true
	}
	feed := &market.EventFeed{Events: []market.GeoEvent{}, FetchedAt: time.Now().UTC()}
	seen := map[string]bool{}
	for _, r := range results {
		st := market.SourceStatus{Name: r.name, OK: r.err == nil}
		if r.err != nil {
			st.Error = r.err.Error()
		}
		for _, e := range r.evs {
			if e.Time.Before(since) || (len(want) > 0 && !want[e.Kind]) || seen[e.ID] {
				continue
			}
			seen[e.ID] = true
			feed.Events = append(feed.Events, e)
			st.Count++
		}
		feed.Sources = append(feed.Sources, st)
	}
	sort.SliceStable(feed.Events, func(i, j int) bool { return feed.Events[i].Time.After(feed.Events[j].Time) })
	if len(feed.Events) > 5000 {
		feed.Events = feed.Events[:5000]
	}
	if len(feed.Events) == 0 && len(results) > 0 {
		allFailed := true
		for _, r := range results {
			if r.err == nil {
				allFailed = false
			}
		}
		if allFailed {
			return nil, errors.New("every event source failed")
		}
	}
	return feed, nil
}

// CountryEvents is Events filtered to one country.
func (s *Service) CountryEvents(ctx context.Context, code string, since time.Time, kinds []string) (*market.EventFeed, error) {
	code = norm(code)
	all, err := s.Events(ctx, since, kinds)
	if err != nil {
		return nil, err
	}
	out := *all
	out.Events = slices.DeleteFunc(slices.Clone(all.Events), func(e market.GeoEvent) bool { return e.Country != code })
	return &out, nil
}

func (s *Service) sanctionsIndex(ctx context.Context) (map[string]*market.CountrySanctions, error) {
	return cache.Get(ctx, s.c, "sanctions", pSanctions, func(ctx context.Context) (map[string]*market.CountrySanctions, error) {
		return chain(ctx, s, "sanctions", s.sanctions, func(ctx context.Context, p market.SanctionsProvider) (map[string]*market.CountrySanctions, error) {
			return p.SanctionsByCountry(ctx)
		})
	})
}

// CountrySanctions summarises designations linked to one country. A country
// with none returns an empty summary, not an error.
func (s *Service) CountrySanctions(ctx context.Context, code string) (*market.CountrySanctions, error) {
	code = norm(code)
	idx, err := s.sanctionsIndex(ctx)
	if err != nil {
		return nil, err
	}
	if cs, ok := idx[code]; ok {
		return cs, nil
	}
	src := ""
	if len(s.sanctions) > 0 {
		src = s.sanctions[0].Name()
	}
	return &market.CountrySanctions{Country: code, Programs: []market.NameCount{}, Sample: []market.SanctionEntry{}, Source: src}, nil
}

// SanctionsMap is the number of designations per country (map layer).
func (s *Service) SanctionsMap(ctx context.Context) (map[string]int, error) {
	idx, err := s.sanctionsIndex(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]int, len(idx))
	for code, cs := range idx {
		out[code] = cs.Total
	}
	return out, nil
}

func (s *Service) SearchSanctions(ctx context.Context, q string, limit int) ([]market.SanctionEntry, error) {
	return chain(ctx, s, "sanctions-search", s.sanctions, func(ctx context.Context, p market.SanctionsProvider) ([]market.SanctionEntry, error) {
		return p.SearchSanctions(ctx, q, limit)
	})
}

// AirTraffic is a live snapshot of aircraft over a country's bounding box.
func (s *Service) AirTraffic(ctx context.Context, code string) (*market.AirTraffic, error) {
	code = norm(code)
	bbox, ok := market.CountryBBox[code]
	if !ok {
		return nil, market.ErrNotFound
	}
	return cache.Get(ctx, s.c, "air:"+code, pAirTraffic, func(ctx context.Context) (*market.AirTraffic, error) {
		at, err := chain(ctx, s, "air", s.air, func(ctx context.Context, p market.AirTrafficProvider) (*market.AirTraffic, error) {
			return p.AirTraffic(ctx, bbox)
		})
		if err == nil {
			at.Country = code
			at.FetchedAt = time.Now().UTC()
		}
		return at, err
	})
}

// CountryStatuses builds the watchlist digest for several countries from data
// that is already cached for the map (advisories + event feeds).
func (s *Service) CountryStatuses(ctx context.Context, codes []string) ([]market.CountryStatus, error) {
	now := time.Now()
	adv, _ := s.Advisories(ctx)
	feed, err := s.Events(ctx, now.Add(-eventWindow), nil)
	if err != nil && adv == nil {
		return nil, err
	}
	out := make([]market.CountryStatus, 0, len(codes))
	for _, code := range codes {
		code = norm(code)
		st := market.CountryStatus{Code: code, FetchedAt: now.UTC()}
		if a, ok := adv[code]; ok {
			st.AdvisoryLevel = a.Level
		}
		if feed != nil {
			for _, e := range feed.Events {
				if e.Country != code {
					continue
				}
				age := now.Sub(e.Time)
				switch e.Kind {
				case "conflict", "protest":
					if age <= 24*time.Hour {
						st.Conflict24h++
					}
				case "outage":
					if age <= 24*time.Hour {
						st.OutageActive = true
					}
				case "outbreak":
					st.Outbreaks30d++
				default:
					if e.Severity == "high" && age <= 7*24*time.Hour {
						st.SevereHazards++
					}
				}
			}
		}
		out = append(out, st)
	}
	return out, nil
}

// IntelSearch looks for q across countries, sanctions designations, recent events
// and news. Each part is best-effort; a failing source leaves its part empty.
func (s *Service) IntelSearch(ctx context.Context, q string) (*market.SearchResults, error) {
	q = strings.TrimSpace(q)
	return cache.Get(ctx, s.c, "osint-search:"+strings.ToLower(q), pSearch2, func(ctx context.Context) (*market.SearchResults, error) {
		out := &market.SearchResults{Query: q, Countries: []market.CountryRef{}, Sanctions: []market.SanctionEntry{}, Events: []market.GeoEvent{}, News: []market.NewsItem{}}
		lq := strings.ToLower(q)
		var wg sync.WaitGroup
		var mu sync.Mutex
		wg.Add(4)
		go func() {
			defer wg.Done()
			cs, err := s.Countries(ctx)
			if err != nil {
				return
			}
			var hits []market.CountryRef
			for _, c := range cs {
				if strings.Contains(strings.ToLower(c.Name), lq) || strings.EqualFold(c.Code, q) {
					hits = append(hits, market.CountryRef{Code: c.Code, Name: c.Name})
				}
			}
			mu.Lock()
			out.Countries = append(out.Countries, hits...)
			mu.Unlock()
		}()
		go func() {
			defer wg.Done()
			if hits, err := s.SearchSanctions(ctx, q, 25); err == nil {
				mu.Lock()
				out.Sanctions = hits
				mu.Unlock()
			}
		}()
		go func() {
			defer wg.Done()
			feed, err := s.Events(ctx, time.Now().Add(-7*24*time.Hour), nil)
			if err != nil {
				return
			}
			code := market.CountryCodeByName(q)
			var hits []market.GeoEvent
			for _, e := range feed.Events {
				if strings.Contains(strings.ToLower(e.Title), lq) || (code != "" && e.Country == code) {
					hits = append(hits, e)
					if len(hits) >= 40 {
						break
					}
				}
			}
			mu.Lock()
			out.Events = append(out.Events, hits...)
			mu.Unlock()
		}()
		go func() {
			defer wg.Done()
			news, err := chain(ctx, s, "news-search", s.newsSearch, func(ctx context.Context, p market.NewsSearchProvider) ([]market.NewsItem, error) {
				return p.SearchNews(ctx, q, 25)
			})
			if err == nil {
				mu.Lock()
				out.News = news
				mu.Unlock()
			}
		}()
		wg.Wait()
		return out, nil
	})
}
