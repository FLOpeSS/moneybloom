// Package opensky adapts the OpenSky Network live aircraft states API
// (keyless, rate-limited) to market.AirTrafficProvider.
package opensky

import (
	"context"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

const defaultBase = "https://opensky-network.org/api"

const maxAircraft = 300
const maxByOrigin = 10

// Provider implements market.AirTrafficProvider.
type Provider struct {
	hc   *httpx.Client
	base string
}

func New(hc *httpx.Client) *Provider { return &Provider{hc: hc, base: defaultBase} }

func (p *Provider) Name() string { return "opensky" }

var _ market.AirTrafficProvider = (*Provider)(nil)

// osResponse mirrors the OpenSky states response. States are heterogeneous
// rows (strings, numbers, bools and nulls), so they are kept as []any.
type osResponse struct {
	Time   int64   `json:"time"`
	States [][]any `json:"states"`
}

// AirTraffic returns a snapshot of aircraft inside bbox. Boxes crossing the
// antimeridian are fetched as two requests and merged.
func (p *Provider) AirTraffic(ctx context.Context, bbox market.BBox) (*market.AirTraffic, error) {
	at := &market.AirTraffic{ByOrigin: []market.NameCount{}, Aircraft: []market.Aircraft{}}
	if bbox.MinLon == 0 && bbox.MaxLon == 0 && bbox.MinLat == 0 && bbox.MaxLat == 0 {
		at.Source = p.Name()
		return at, nil
	}

	boxes := []market.BBox{bbox}
	if bbox.MinLon > bbox.MaxLon {
		boxes = []market.BBox{
			{MinLon: bbox.MinLon, MinLat: bbox.MinLat, MaxLon: 180, MaxLat: bbox.MaxLat},
			{MinLon: -180, MinLat: bbox.MinLat, MaxLon: bbox.MaxLon, MaxLat: bbox.MaxLat},
		}
	}

	var states [][]any
	for _, b := range boxes {
		resp, err := p.fetch(ctx, b)
		if err != nil {
			return nil, err
		}
		states = append(states, resp.States...)
	}

	fill(at, states)
	at.Source = p.Name()
	return at, nil
}

func (p *Provider) fetch(ctx context.Context, bbox market.BBox) (*osResponse, error) {
	v := url.Values{}
	v.Set("lamin", strconv.FormatFloat(bbox.MinLat, 'f', -1, 64))
	v.Set("lomin", strconv.FormatFloat(bbox.MinLon, 'f', -1, 64))
	v.Set("lamax", strconv.FormatFloat(bbox.MaxLat, 'f', -1, 64))
	v.Set("lomax", strconv.FormatFloat(bbox.MaxLon, 'f', -1, 64))
	var resp osResponse
	if err := p.hc.GetJSON(ctx, httpx.Request{URL: p.base + "/states/all?" + v.Encode()}, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// fill aggregates the raw state rows into an AirTraffic snapshot.
func fill(at *market.AirTraffic, states [][]any) {
	type ac struct {
		aircraft market.Aircraft
		onGround bool
	}
	originCounts := map[string]int{}
	var positioned []ac
	for _, row := range states {
		lon, lok := num(row, 5)
		lat, latok := num(row, 6)
		if !lok || !latok {
			continue // no position
		}
		origin := text(row, 2)
		if origin != "" {
			originCounts[origin]++
		}
		alt, ok := num(row, 7) // baro altitude
		if !ok {
			alt, _ = num(row, 13) // geo altitude fallback
		}
		ground := boolean(row, 8)
		vel, _ := num(row, 9)
		hdg, _ := num(row, 10)
		positioned = append(positioned, ac{
			aircraft: market.Aircraft{
				ICAO24:     text(row, 0),
				Callsign:   text(row, 1),
				Origin:     origin,
				Lat:        lat,
				Lon:        lon,
				AltitudeM:  alt,
				VelocityMS: vel,
				Heading:    hdg,
				OnGround:   ground,
			},
			onGround: ground,
		})
	}
	at.Count = len(positioned)

	byOrigin := make([]market.NameCount, 0, len(originCounts))
	for o, c := range originCounts {
		byOrigin = append(byOrigin, market.NameCount{Name: o, Count: c})
	}
	sort.Slice(byOrigin, func(i, j int) bool {
		if byOrigin[i].Count != byOrigin[j].Count {
			return byOrigin[i].Count > byOrigin[j].Count
		}
		return byOrigin[i].Name < byOrigin[j].Name
	})
	if len(byOrigin) > maxByOrigin {
		byOrigin = byOrigin[:maxByOrigin]
	}
	at.ByOrigin = byOrigin

	// Airborne first, then by altitude descending.
	sort.SliceStable(positioned, func(i, j int) bool {
		if positioned[i].onGround != positioned[j].onGround {
			return !positioned[i].onGround
		}
		return positioned[i].aircraft.AltitudeM > positioned[j].aircraft.AltitudeM
	})
	if len(positioned) > maxAircraft {
		positioned = positioned[:maxAircraft]
	}
	at.Aircraft = at.Aircraft[:0]
	for _, p := range positioned {
		at.Aircraft = append(at.Aircraft, p.aircraft)
	}
}

// text returns the trimmed string at index i (empty when absent or null).
func text(row []any, i int) string {
	if i < len(row) {
		if s, ok := row[i].(string); ok {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

// num returns the float64 at index i and whether it was present (non-null).
func num(row []any, i int) (float64, bool) {
	if i < len(row) {
		if f, ok := row[i].(float64); ok {
			return f, true
		}
	}
	return 0, false
}

// boolean returns the bool at index i (false when absent or null).
func boolean(row []any, i int) bool {
	if i < len(row) {
		if b, ok := row[i].(bool); ok {
			return b
		}
	}
	return false
}
