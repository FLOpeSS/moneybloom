// Package gdacs adapts the GDACS disaster-alert API (keyless) to
// market.HazardProvider. The response is a GeoJSON FeatureCollection keyed by
// a country search. Earthquakes are deliberately dropped — the USGS provider
// covers them with better detail.
package gdacs

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

const defaultBase = "https://www.gdacs.org/gdacsapi/api/events/geteventlist/SEARCH"

type Provider struct {
	hc   *httpx.Client
	base string
}

func New(hc *httpx.Client) *Provider { return &Provider{hc: hc, base: defaultBase} }

func (p *Provider) Name() string { return "gdacs" }

var (
	_ market.HazardProvider    = (*Provider)(nil)
	_ market.EventFeedProvider = (*Provider)(nil)
)

// Hazards returns GDACS disaster alerts for one country in the last 120 days.
// An empty country (no ISO3) or an empty result is normal, not an error.
func (p *Provider) Hazards(ctx context.Context, c market.Country, _ market.BBox) ([]market.Hazard, error) {
	if strings.TrimSpace(c.ISO3) == "" {
		return []market.Hazard{}, nil
	}
	now := time.Now().UTC()
	u := fmt.Sprintf("%s?country=%s&fromdate=%s&todate=%s",
		p.base, url.QueryEscape(c.ISO3),
		now.AddDate(0, 0, -120).Format("2006-01-02"),
		now.Format("2006-01-02"))

	body, err := p.hc.Get(ctx, httpx.Request{URL: u})
	if err != nil {
		return nil, err
	}
	// GDACS returns 204 No Content when there are no events.
	if len(bytes.TrimSpace(body)) == 0 {
		return []market.Hazard{}, nil
	}

	var fc gdacsFC
	if err := json.Unmarshal(body, &fc); err != nil {
		return nil, fmt.Errorf("decode gdacs: %w", err)
	}

	out := make([]market.Hazard, 0, len(fc.Features))
	for _, f := range fc.Features {
		kind := eventKind(f.Properties.EventType)
		if kind == "earthquake" {
			continue
		}
		title := f.Properties.EventName
		if title == "" {
			title = f.Properties.Name
		}
		if title == "" {
			title = f.Properties.Description
		}
		h := market.Hazard{
			Kind:  kind,
			Title: withKind(kind, strings.TrimSpace(title)),
			Alert: strings.ToLower(f.Properties.AlertLevel),
			// Long-running events (droughts) can start years ago; date them by
			// their latest update so ongoing events don't look stale.
			Time:   latest(parseFromDate(f.Properties.FromDate), parseFromDate(f.Properties.ToDate)),
			URL:    reportURL(f.Properties),
			Source: p.Name(),
		}
		if len(f.Geometry.Coordinates) >= 2 {
			h.Lon = f.Geometry.Coordinates[0]
			h.Lat = f.Geometry.Coordinates[1]
		}
		out = append(out, h)
	}
	return out, nil
}

// Events returns the global GDACS event list for since…today. Earthquakes are
// dropped (the USGS provider covers them with better detail).
func (p *Provider) Events(ctx context.Context, since time.Time) ([]market.GeoEvent, error) {
	now := time.Now().UTC()
	from := since
	if from.IsZero() {
		from = now.AddDate(0, 0, -120)
	}
	u := fmt.Sprintf("%s?fromdate=%s&todate=%s",
		p.base, from.Format("2006-01-02"), now.Format("2006-01-02"))

	body, err := p.hc.Get(ctx, httpx.Request{URL: u})
	if err != nil {
		return nil, err
	}
	// GDACS returns 204 No Content when there are no events.
	if len(bytes.TrimSpace(body)) == 0 {
		return []market.GeoEvent{}, nil
	}

	var fc gdacsFC
	if err := json.Unmarshal(body, &fc); err != nil {
		return nil, fmt.Errorf("decode gdacs: %w", err)
	}

	out := make([]market.GeoEvent, 0, len(fc.Features))
	for _, f := range fc.Features {
		kind := eventKind(f.Properties.EventType)
		if kind == "earthquake" {
			continue
		}
		title := f.Properties.EventName
		if title == "" {
			title = f.Properties.Name
		}
		if title == "" {
			title = f.Properties.Description
		}
		ev := market.GeoEvent{
			ID:       fmt.Sprintf("gdacs:%s%d", f.Properties.EventType, f.Properties.EventID),
			Kind:     kind,
			Title:    withKind(kind, strings.TrimSpace(title)),
			Time:     latest(parseFromDate(f.Properties.FromDate), parseFromDate(f.Properties.ToDate)),
			Country:  countryForProps(f.Properties),
			Severity: alertSeverity(f.Properties.AlertLevel),
			URL:      reportURL(f.Properties),
			Source:   p.Name(),
		}
		if len(f.Geometry.Coordinates) >= 2 {
			ev.Lon = f.Geometry.Coordinates[0]
			ev.Lat = f.Geometry.Coordinates[1]
		}
		out = append(out, ev)
	}
	return out, nil
}

// alertSeverity maps a GDACS alert level to the GeoEvent severity scale.
func alertSeverity(level string) string {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "red":
		return "high"
	case "orange":
		return "medium"
	default:
		return "low"
	}
}

// countryForProps resolves an event's ISO2 country: the ISO3 code first, then
// the free-text country name (which is empty for some GDACS events).
func countryForProps(p gdacsProps) string {
	if code := market.ISO3ToISO2[strings.ToUpper(strings.TrimSpace(p.ISO3))]; code != "" {
		return code
	}
	return market.CountryCodeByName(p.Country)
}

type gdacsFC struct {
	Features []gdacsFeature `json:"features"`
}

type gdacsFeature struct {
	Geometry   gdacsGeometry `json:"geometry"`
	Properties gdacsProps    `json:"properties"`
}

type gdacsGeometry struct {
	Coordinates []float64 `json:"coordinates"`
}

type gdacsProps struct {
	EventType   string `json:"eventtype"`
	EventID     int    `json:"eventid"`
	EpisodeID   int    `json:"episodeid"`
	EventName   string `json:"eventname"`
	Name        string `json:"name"`
	Description string `json:"description"`
	AlertLevel  string `json:"alertlevel"`
	FromDate    string `json:"fromdate"`
	ToDate      string `json:"todate"`
	ISO3        string `json:"iso3"`
	Country     string `json:"country"`
	URL         struct {
		Report string `json:"report"`
	} `json:"url"`
}

// eventKind maps a GDACS event type to a market.Hazard kind.
func eventKind(t string) string {
	switch strings.ToUpper(t) {
	case "EQ":
		return "earthquake"
	case "TC":
		return "cyclone"
	case "FL":
		return "flood"
	case "VO":
		return "volcano"
	case "DR":
		return "drought"
	case "WF":
		return "wildfire"
	case "TS":
		return "tsunami"
	default:
		return "other"
	}
}

// parseFromDate parses GDACS "2006-01-02T15:04:05" timestamps as UTC.
func parseFromDate(s string) time.Time {
	if t, err := time.Parse("2006-01-02T15:04:05", s); err == nil {
		return t.UTC()
	}
	return time.Time{}
}

// reportURL prefers the report link in the feed and falls back to a
// constructed report URL.
func reportURL(p gdacsProps) string {
	if p.URL.Report != "" {
		return p.URL.Report
	}
	return fmt.Sprintf("https://www.gdacs.org/report.aspx?eventid=%d&episodeid=%d&eventtype=%s",
		p.EventID, p.EpisodeID, p.EventType)
}

func latest(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// withKind prefixes event names that don't say what they are: GDACS names
// droughts after a region ("Europe-2026"), so the title alone is unclear.
func withKind(kind, title string) string {
	label := map[string]string{
		"flood": "Flood", "cyclone": "Tropical cyclone", "drought": "Drought",
		"volcano": "Volcano", "wildfire": "Wildfire", "tsunami": "Tsunami",
	}[kind]
	if label == "" || title == "" {
		if title == "" {
			return label
		}
		return title
	}
	if strings.Contains(strings.ToLower(title), strings.ToLower(strings.Fields(label)[0])) ||
		(kind == "cyclone" && (strings.Contains(strings.ToLower(title), "storm") || strings.Contains(strings.ToLower(title), "typhoon") || strings.Contains(strings.ToLower(title), "hurricane"))) {
		return title
	}
	return label + " · " + title
}
