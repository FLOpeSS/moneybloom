// Package ioda adapts IODA (Georgia Tech) internet-outage alerts to
// market.EventFeedProvider. Alerts are keyless and per-country; each alert
// maps to one outage signal, then alerts of the same country within six hours
// are merged into a single episode. Positions are the country's centroid
// (Approx), not the true outage location.
package ioda

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

const (
	defaultBase = "https://api.ioda.inetintel.cc.gatech.edu/v2"
	alertLimit  = 5000
	window      = 7 * 24 * time.Hour
	mergeWithin = 6 * time.Hour
)

type Provider struct {
	hc   *httpx.Client
	base string
}

func New(hc *httpx.Client) *Provider { return &Provider{hc: hc, base: defaultBase} }

func (p *Provider) Name() string { return "ioda" }

var _ market.EventFeedProvider = (*Provider)(nil)

// Events returns merged internet-outage signals for the last 7 days (or less,
// if the caller asked for a shorter window). Alerts with no severity (IODA's
// "normal" recovery level) and countries without a centroid are skipped.
func (p *Provider) Events(ctx context.Context, since time.Time) ([]market.GeoEvent, error) {
	now := time.Now().UTC()
	from := now.Add(-window)
	if since.After(from) {
		from = since
	}

	u := fmt.Sprintf("%s/outages/alerts?from=%d&until=%d&entityType=%s&limit=%d",
		p.base, from.Unix(), now.Unix(), url.QueryEscape("country"), alertLimit)
	var resp alertsResponse
	if err := p.hc.GetJSON(ctx, httpx.Request{URL: u}, &resp); err != nil {
		return nil, err
	}

	type alert struct {
		iso2, name string
		t          time.Time
		rank       int
		sev        string
		ds         string
	}
	byCountry := map[string][]alert{}
	for _, al := range resp.Data {
		if al.Entity.Type != "country" {
			continue
		}
		iso2 := strings.ToUpper(strings.TrimSpace(al.Entity.Code))
		if _, ok := market.CountryCentroid[iso2]; !ok {
			continue
		}
		sev, ok := mapSeverity(al.Level)
		if !ok {
			continue
		}
		t := time.Unix(al.Time, 0).UTC()
		byCountry[iso2] = append(byCountry[iso2], alert{
			iso2: iso2,
			name: al.Entity.Name,
			t:    t,
			rank: sevRank(sev),
			sev:  sev,
			ds:   datasourceName(al.Datasource),
		})
	}

	out := make([]market.GeoEvent, 0, len(byCountry))
	for iso2, as := range byCountry {
		sort.Slice(as, func(i, j int) bool { return as[i].t.Before(as[j].t) })
		for len(as) > 0 {
			start := as[0].t
			best := as[0]
			end := 1
			for end < len(as) && as[end].t.Sub(start) <= mergeWithin {
				if as[end].rank > best.rank {
					best = as[end]
				}
				end++
			}
			c := market.CountryCentroid[iso2]
			out = append(out, market.GeoEvent{
				ID:       fmt.Sprintf("ioda:%s:%d", iso2, start.Unix()),
				Kind:     "outage",
				Title:    fmt.Sprintf("Internet outage signal — %s (%s)", best.name, best.ds),
				Time:     start,
				Lat:      c[0],
				Lon:      c[1],
				Country:  iso2,
				Severity: best.sev,
				URL:      "https://ioda.inetintel.cc.gatech.edu/country/" + iso2,
				Source:   "ioda",
				Approx:   true,
			})
			as = as[end:]
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time.After(out[j].Time) })
	return out, nil
}

// mapSeverity maps an IODA alert level to a severity. "normal" is IODA's
// recovery signal (no outage) and yields ok == false so it is skipped.
func mapSeverity(level string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "critical":
		return "high", true
	case "warning":
		return "medium", true
	case "normal":
		return "", false
	default:
		return "low", true
	}
}

func sevRank(sev string) int {
	switch sev {
	case "high":
		return 3
	case "medium":
		return 2
	default:
		return 1
	}
}

// datasourceName maps an IODA datasource id to a human-readable label.
func datasourceName(ds string) string {
	switch ds {
	case "bgp":
		return "BGP"
	case "ping-slash24":
		return "active probing"
	case "merit-nt":
		return "network telescope"
	case "gtr":
		return "Google Transparency Report"
	default:
		return ds
	}
}

type alertsResponse struct {
	Data []alertEntry `json:"data"`
}

type alertEntry struct {
	Datasource string      `json:"datasource"`
	Entity     alertEntity `json:"entity"`
	Time       int64       `json:"time"`
	Level      string      `json:"level"`
}

type alertEntity struct {
	Code string `json:"code"`
	Name string `json:"name"`
	Type string `json:"type"`
}
