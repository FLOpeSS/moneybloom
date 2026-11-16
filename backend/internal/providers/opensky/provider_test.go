package opensky

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return b
}

func newTestProvider(t *testing.T, handler http.Handler) *Provider {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	p := New(httpx.New())
	p.base = srv.URL
	return p
}

func TestAirTrafficMapping(t *testing.T) {
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(readFixture(t, "states.json"))
	}))

	at, err := p.AirTraffic(context.Background(), market.BBox{MinLon: -75, MinLat: -10, MaxLon: -35, MaxLat: 5})
	if err != nil {
		t.Fatal(err)
	}

	// The null-position state (cd5678) is skipped.
	if at.Count != 4 {
		t.Errorf("Count = %d, want 4", at.Count)
	}
	if at.Source != "opensky" {
		t.Errorf("Source = %q", at.Source)
	}

	// ByOrigin: Brazil=2, Chile=2 (ties alphabetical).
	if len(at.ByOrigin) != 2 {
		t.Fatalf("ByOrigin = %+v, want 2 entries", at.ByOrigin)
	}
	if at.ByOrigin[0].Name != "Brazil" || at.ByOrigin[0].Count != 2 {
		t.Errorf("ByOrigin[0] = %+v, want Brazil 2", at.ByOrigin[0])
	}
	if at.ByOrigin[1].Name != "Chile" || at.ByOrigin[1].Count != 2 {
		t.Errorf("ByOrigin[1] = %+v, want Chile 2", at.ByOrigin[1])
	}

	// Airborne first, then altitude desc: ab1234 (11887) then e49eef (3535).
	if len(at.Aircraft) != 4 {
		t.Fatalf("Aircraft = %d, want 4", len(at.Aircraft))
	}
	if at.Aircraft[0].ICAO24 != "ab1234" || at.Aircraft[0].OnGround {
		t.Errorf("Aircraft[0] = %+v, want airborne ab1234", at.Aircraft[0])
	}
	if at.Aircraft[0].Callsign != "LAT8001" {
		t.Errorf("callsign not trimmed: %q", at.Aircraft[0].Callsign)
	}
	if at.Aircraft[0].AltitudeM != 11887.2 {
		t.Errorf("Aircraft[0] altitude = %v, want 11887.2", at.Aircraft[0].AltitudeM)
	}
	if at.Aircraft[1].ICAO24 != "e49eef" {
		t.Errorf("Aircraft[1] = %+v, want e49eef", at.Aircraft[1])
	}
	// baro altitude preferred over geo.
	if at.Aircraft[1].AltitudeM != 3535.68 {
		t.Errorf("Aircraft[1] altitude = %v, want baro 3535.68", at.Aircraft[1].AltitudeM)
	}
	// Grounded states follow, baro null -> geo null -> 0.
	if !at.Aircraft[2].OnGround || at.Aircraft[3].OnGround == false {
		t.Errorf("Aircraft[2:3] should be grounded: %+v", at.Aircraft[2:])
	}
	for _, a := range at.Aircraft {
		if a.ICAO24 == "cd5678" {
			t.Error("null-position state must be skipped")
		}
	}
}

func TestAirTrafficEmpty(t *testing.T) {
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `{"time":1,"states":[]}`)
	}))
	at, err := p.AirTraffic(context.Background(), market.BBox{MinLon: -75, MinLat: -10, MaxLon: -35, MaxLat: 5})
	if err != nil {
		t.Fatalf("empty states must not error: %v", err)
	}
	if at.Count != 0 {
		t.Errorf("Count = %d, want 0", at.Count)
	}
}

func TestAirTrafficNullStates(t *testing.T) {
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprint(w, `{"time":1,"states":null}`)
	}))
	at, err := p.AirTraffic(context.Background(), market.BBox{MinLon: -75, MinLat: -10, MaxLon: -35, MaxLat: 5})
	if err != nil {
		t.Fatalf("null states must not error: %v", err)
	}
	if at.Count != 0 {
		t.Errorf("Count = %d, want 0", at.Count)
	}
}

func TestAntimeridian(t *testing.T) {
	var queries []string
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.RawQuery)
		_, _ = fmt.Fprint(w, `{"time":1,"states":[["aaaaaa","TEST ","Russia",1,1,150,55,9000,false,100,90,null,null,null,null,false,0]]}`)
	}))

	bbox := market.BBox{MinLon: 170, MinLat: 50, MaxLon: -170, MaxLat: 60}
	at, err := p.AirTraffic(context.Background(), bbox)
	if err != nil {
		t.Fatal(err)
	}
	if len(queries) != 2 {
		t.Fatalf("antimeridian made %d requests, want 2", len(queries))
	}
	if !strings.Contains(queries[0], "lomin=170") || !strings.Contains(queries[0], "lomax=180") {
		t.Errorf("first request wrong: %q", queries[0])
	}
	if !strings.Contains(queries[1], "lomin=-180") || !strings.Contains(queries[1], "lomax=-170") {
		t.Errorf("second request wrong: %q", queries[1])
	}
	if at.Count != 2 { // one state per request, merged
		t.Errorf("Count = %d, want 2 (merged)", at.Count)
	}
}

func TestRateLimited(t *testing.T) {
	p := newTestProvider(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	_, err := p.AirTraffic(context.Background(), market.BBox{MinLon: -75, MinLat: -10, MaxLon: -35, MaxLat: 5})
	if !errors.Is(err, market.ErrRateLimited) {
		t.Fatalf("429 must map to ErrRateLimited, got %v", err)
	}
}

func TestAirTrafficZeroBox(t *testing.T) {
	p := New(httpx.New())
	at, err := p.AirTraffic(context.Background(), market.BBox{})
	if err != nil {
		t.Fatal(err)
	}
	if at.Count != 0 {
		t.Errorf("Count = %d, want 0", at.Count)
	}
}
