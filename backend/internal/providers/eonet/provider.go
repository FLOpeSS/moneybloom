// Package eonet adapts NASA EONET natural-event catalogue (keyless) to
// market.EventFeedProvider. It returns currently open events from the last
// 30 days, located to a country with market.CountryAt (real borders).
package eonet

import (
	"context"
	"math"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

const (
	defaultBase = "https://eonet.gsfc.nasa.gov/api/v3/events"

	// EONET is slow (~10 s); give it room within the shared client's 30 s ceiling.
	eonetTimeout = 25 * time.Second
)

type Provider struct {
	hc   *httpx.Client
	base string
}

func New(hc *httpx.Client) *Provider { return &Provider{hc: hc, base: defaultBase} }

func (p *Provider) Name() string { return "eonet" }

var _ market.EventFeedProvider = (*Provider)(nil)

// Events returns open EONET natural events. `since` is ignored: the API's
// days=30 window already bounds the result and the service applies its own
// window on top.
func (p *Provider) Events(ctx context.Context, _ time.Time) ([]market.GeoEvent, error) {
	ctx, cancel := context.WithTimeout(ctx, eonetTimeout)
	defer cancel()

	var resp eonetResponse
	if err := p.hc.GetJSON(ctx, httpx.Request{URL: p.base + "?status=open&days=30"}, &resp); err != nil {
		return nil, err
	}

	out := make([]market.GeoEvent, 0, len(resp.Events))
	for _, e := range resp.Events {
		kind, ok := eonetKind(e)
		if !ok {
			continue
		}
		geom, ok := lastGeometry(e)
		if !ok {
			continue
		}
		lon, lat := geomPoint(geom)
		out = append(out, market.GeoEvent{
			ID:       "eonet:" + e.ID,
			Kind:     kind,
			Title:    e.Title,
			Time:     parseEONETDate(geom.Date),
			Lat:      lat,
			Lon:      lon,
			Country:  countryAt(lon, lat),
			Severity: eonetSeverity(kind, geom.MagnitudeValue),
			URL:      sourceURL(e),
			Source:   p.Name(),
		})
	}
	return out, nil
}

type eonetResponse struct {
	Events []eonetEvent `json:"events"`
}

type eonetEvent struct {
	ID         string          `json:"id"`
	Title      string          `json:"title"`
	Link       string          `json:"link"`
	Categories []eonetCategory `json:"categories"`
	Sources    []eonetSource   `json:"sources"`
	Geometry   []eonetGeometry `json:"geometry"`
}

type eonetCategory struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type eonetSource struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

type eonetGeometry struct {
	Date           string  `json:"date"`
	Type           string  `json:"type"`
	Coordinates    any     `json:"coordinates"`
	MagnitudeValue float64 `json:"magnitudeValue"`
	MagnitudeUnit  string  `json:"magnitudeUnit"`
}

// eonetKind maps an event's categories to a GeoEvent kind. Earthquakes are
// reported as ok=false (the USGS provider covers them).
func eonetKind(e eonetEvent) (string, bool) {
	for _, c := range e.Categories {
		if c.ID == "earthquakes" {
			return "", false
		}
	}
	cat := ""
	if len(e.Categories) > 0 {
		cat = e.Categories[0].ID
	}
	switch cat {
	case "severeStorms":
		return "cyclone", true
	case "wildfires":
		return "wildfire", true
	case "volcanoes":
		return "volcano", true
	case "floods":
		return "flood", true
	case "drought":
		return "drought", true
	default:
		return "other", true
	}
}

// eonetSeverity scores an event. Storm severity uses the wind magnitude in
// knots (34 kt = tropical storm, 64 kt = hurricane).
func eonetSeverity(kind string, mag float64) string {
	switch kind {
	case "cyclone":
		switch {
		case mag >= 64:
			return "high"
		case mag >= 34:
			return "medium"
		default:
			return "low"
		}
	case "wildfire", "volcano":
		return "medium"
	default:
		return "low"
	}
}

// lastGeometry returns the event's most recent geometry element.
func lastGeometry(e eonetEvent) (eonetGeometry, bool) {
	if len(e.Geometry) == 0 {
		return eonetGeometry{}, false
	}
	return e.Geometry[len(e.Geometry)-1], true
}

// sourceURL prefers the first source's URL and falls back to the event link.
func sourceURL(e eonetEvent) string {
	if len(e.Sources) > 0 && e.Sources[0].URL != "" {
		return e.Sources[0].URL
	}
	return e.Link
}

// parseEONETDate parses an EONET "2006-01-02T15:04:05Z" timestamp as UTC.
func parseEONETDate(s string) time.Time {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UTC()
	}
	return time.Time{}
}

// geomPoint extracts a lon/lat point from a geometry element. Points use
// [lon, lat]; polygons reduce to the centroid of their outer ring.
func geomPoint(g eonetGeometry) (lon, lat float64) {
	if g.Type == "Polygon" {
		return polygonCentroid(g.Coordinates)
	}
	return pointCoords(g.Coordinates)
}

func pointCoords(c any) (lon, lat float64) {
	arr, ok := c.([]any)
	if !ok || len(arr) < 2 {
		return 0, 0
	}
	return toFloat(arr[0]), toFloat(arr[1])
}

// polygonCentroid averages the outer ring's vertices (dropping a closing
// duplicate of the first vertex) — a simple, deterministic centroid.
func polygonCentroid(c any) (lon, lat float64) {
	rings, ok := c.([]any)
	if !ok || len(rings) == 0 {
		return 0, 0
	}
	ring, ok := rings[0].([]any)
	if !ok {
		return 0, 0
	}
	type pt struct{ lon, lat float64 }
	pts := make([]pt, 0, len(ring))
	for _, p := range ring {
		raw, ok := p.([]any)
		if !ok || len(raw) < 2 {
			continue
		}
		pts = append(pts, pt{toFloat(raw[0]), toFloat(raw[1])})
	}
	if len(pts) == 0 {
		return 0, 0
	}
	if len(pts) > 1 && pts[0] == pts[len(pts)-1] {
		pts = pts[:len(pts)-1]
	}
	var slon, slat float64
	for _, p := range pts {
		slon += p.lon
		slat += p.lat
	}
	return slon / float64(len(pts)), slat / float64(len(pts))
}

func toFloat(v any) float64 {
	if f, ok := v.(float64); ok {
		return f
	}
	return 0
}

// countryAt locates the point with real country borders (market.CountryAt).
// Only if that misses (small islands, points just off a 1:110m coastline) does
// it fall back to the smallest *small* bounding box containing the point; big
// boxes are ignored there because they overlap neighbours (the US box covers
// northern Mexico).
func countryAt(lon, lat float64) string {
	if c := market.CountryAt(lat, lon); c != "" {
		return c
	}
	const maxFallbackArea = 60.0 // deg²; roughly the size of a large island state
	best := ""
	bestArea := math.Inf(1)
	for code, b := range market.CountryBBox {
		if !bboxContainsPoint(b, lon, lat) {
			continue
		}
		if a := bboxArea(b); a < bestArea && a <= maxFallbackArea {
			bestArea = a
			best = code
		}
	}
	return best
}

func bboxContainsPoint(b market.BBox, lon, lat float64) bool {
	if lat < b.MinLat || lat > b.MaxLat {
		return false
	}
	if b.MinLon <= b.MaxLon {
		return lon >= b.MinLon && lon <= b.MaxLon
	}
	return lon >= b.MinLon || lon <= b.MaxLon
}

func bboxArea(b market.BBox) float64 {
	w := b.MaxLon - b.MinLon
	if b.MinLon > b.MaxLon {
		w = 360 + b.MaxLon - b.MinLon
	}
	return w * (b.MaxLat - b.MinLat)
}
