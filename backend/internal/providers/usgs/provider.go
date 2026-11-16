// Package usgs adapts the USGS FDSN earthquake catalogue (keyless) to
// market.HazardProvider. It returns earthquakes ≥ M4.5 in the last 30 days
// for one country's bounding box, then filters neighbours out by matching the
// event's place description against the country name (and common aliases).
package usgs

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

const (
	defaultBase     = "https://earthquake.usgs.gov/fdsnws/event/1/query"
	defaultFeedBase = "https://earthquake.usgs.gov/earthquakes/feed/v1.0/summary/4.5_month.geojson"
)

type Provider struct {
	hc       *httpx.Client
	base     string
	feedBase string
}

func New(hc *httpx.Client) *Provider {
	return &Provider{hc: hc, base: defaultBase, feedBase: defaultFeedBase}
}

func (p *Provider) Name() string { return "usgs" }

var (
	_ market.HazardProvider    = (*Provider)(nil)
	_ market.EventFeedProvider = (*Provider)(nil)
)

// Hazards returns USGS earthquakes ≥ M4.5 in the last 30 days within the
// country bbox. A zero bbox means "unknown location" → empty result.
func (p *Provider) Hazards(ctx context.Context, c market.Country, bbox market.BBox) ([]market.Hazard, error) {
	if bbox == (market.BBox{}) {
		return []market.Hazard{}, nil
	}

	minLon, maxLon := bbox.MinLon, bbox.MaxLon
	if bbox.MinLon > bbox.MaxLon {
		// Crosses the antimeridian: USGS accepts longitudes in −360..360, so
		// widen the east edge past +180 to cover the wrap.
		maxLon = bbox.MaxLon + 360
	}

	start := time.Now().UTC().AddDate(0, 0, -30).Format("2006-01-02")
	u := fmt.Sprintf("%s?format=geojson&minmagnitude=4.5&starttime=%s&orderby=time&limit=50&minlatitude=%s&maxlatitude=%s&minlongitude=%s&maxlongitude=%s",
		p.base, url.QueryEscape(start),
		formatCoord(bbox.MinLat), formatCoord(bbox.MaxLat),
		formatCoord(minLon), formatCoord(maxLon))

	var fc usgsFC
	if err := p.hc.GetJSON(ctx, httpx.Request{URL: u}, &fc); err != nil {
		return nil, err
	}

	out := make([]market.Hazard, 0, len(fc.Features))
	for _, f := range fc.Features {
		if len(f.Geometry.Coordinates) < 2 {
			continue
		}
		lon, lat := f.Geometry.Coordinates[0], f.Geometry.Coordinates[1]
		if !keepEvent(c, f.Properties.Place, lon, lat, bbox) {
			continue
		}
		out = append(out, market.Hazard{
			Kind:      "earthquake",
			Title:     fmt.Sprintf("M%.1f — %s", f.Properties.Mag, f.Properties.Place),
			Magnitude: f.Properties.Mag,
			Time:      time.UnixMilli(f.Properties.Time).UTC(),
			URL:       f.Properties.URL,
			Lat:       lat,
			Lon:       lon,
			Source:    p.Name(),
		})
	}
	return out, nil
}

// Events returns the global USGS M4.5+ feed (last ~30 days) filtered to
// `since`. The feed is monthly so a 30-day window is fully covered.
func (p *Provider) Events(ctx context.Context, since time.Time) ([]market.GeoEvent, error) {
	var fc usgsFC
	if err := p.hc.GetJSON(ctx, httpx.Request{URL: p.feedBase}, &fc); err != nil {
		return nil, err
	}

	out := make([]market.GeoEvent, 0, len(fc.Features))
	for _, f := range fc.Features {
		t := time.UnixMilli(f.Properties.Time).UTC()
		if t.Before(since) {
			continue
		}
		if len(f.Geometry.Coordinates) < 2 {
			continue
		}
		lon, lat := f.Geometry.Coordinates[0], f.Geometry.Coordinates[1]
		out = append(out, market.GeoEvent{
			ID:        "usgs:" + f.ID,
			Kind:      "earthquake",
			Title:     fmt.Sprintf("M%.1f — %s", f.Properties.Mag, f.Properties.Place),
			Time:      t,
			Lat:       lat,
			Lon:       lon,
			Country:   countryForPlace(f.Properties.Place),
			Severity:  magSeverity(f.Properties.Mag),
			Magnitude: f.Properties.Mag,
			URL:       f.Properties.URL,
			Source:    p.Name(),
		})
	}
	return out, nil
}

// magSeverity buckets a USGS magnitude into the GeoEvent severity scale.
func magSeverity(mag float64) string {
	switch {
	case mag >= 6.5:
		return "high"
	case mag >= 5.5:
		return "medium"
	default:
		return "low"
	}
}

// countryForPlace resolves the trailing place component ("…, Chile",
// "…, California") to ISO2. US state names/abbreviations map to "US" via the
// package's alias list; offshore places with no country suffix resolve to "".
func countryForPlace(place string) string {
	last := strings.TrimSpace(place)
	if i := strings.LastIndexByte(place, ','); i >= 0 {
		last = strings.TrimSpace(place[i+1:])
	}
	if code := market.CountryCodeByName(last); code != "" {
		return code
	}
	for _, a := range countryAliases["US"] {
		if strings.EqualFold(a, last) {
			return "US"
		}
	}
	return ""
}

type usgsFC struct {
	Features []usgsFeature `json:"features"`
}

type usgsFeature struct {
	ID         string       `json:"id"`
	Geometry   usgsGeometry `json:"geometry"`
	Properties usgsProps    `json:"properties"`
}

type usgsGeometry struct {
	Coordinates []float64 `json:"coordinates"`
}

type usgsProps struct {
	Mag   float64 `json:"mag"`
	Place string  `json:"place"`
	Time  int64   `json:"time"` // ms since epoch
	URL   string  `json:"url"`
}

// formatCoord formats a coordinate for the query string.
func formatCoord(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// keepEvent decides whether an event belongs to the country. A place that
// names the country (or an alias) is kept; a place with no country suffix
// (offshore region names like "Kermadec Islands region") is kept only if its
// epicentre lies inside the bbox. Anything else — a neighbouring country's
// event inside our bbox — is dropped.
func keepEvent(c market.Country, place string, lon, lat float64, bbox market.BBox) bool {
	lp := strings.ToLower(place)
	for _, term := range matchTerms(c) {
		if containsWord(lp, term) {
			return true
		}
	}
	if !strings.Contains(place, ",") && bboxContains(bbox, lon, lat) {
		return true
	}
	return false
}

// matchTerms returns the lower-cased country name plus any common aliases the
// USGS uses in place strings (World Bank names often differ).
func matchTerms(c market.Country) []string {
	terms := []string{strings.ToLower(c.Name)}
	for _, a := range countryAliases[c.Code] {
		terms = append(terms, strings.ToLower(a))
	}
	return terms
}

// containsWord reports whether haystack contains needle as a whole word
// (bounded by non-letters), so "Niger" does not match "Nigeria".
func containsWord(haystack, needle string) bool {
	if needle == "" {
		return false
	}
	for {
		i := strings.Index(haystack, needle)
		if i < 0 {
			return false
		}
		before := i == 0 || !isLetter(haystack[i-1])
		after := i+len(needle) == len(haystack) || !isLetter(haystack[i+len(needle)])
		if before && after {
			return true
		}
		haystack = haystack[i+len(needle):]
	}
}

func isLetter(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// bboxContains reports whether (lon, lat) is inside bbox, handling boxes that
// cross the antimeridian (MinLon > MaxLon).
func bboxContains(b market.BBox, lon, lat float64) bool {
	if lat < b.MinLat || lat > b.MaxLat {
		return false
	}
	if b.MinLon <= b.MaxLon {
		return lon >= b.MinLon && lon <= b.MaxLon
	}
	return lon >= b.MinLon || lon <= b.MaxLon
}
