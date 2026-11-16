// Package gdelt adapts the GDELT 2.0 event export files (keyless 15-minute
// CSV dumps) to market.EventFeedProvider. It surfaces conflict and protest
// signals — machine-coded from news, so every event is Unverified.
//
// The rate-limited GDELT HTTP API is deliberately not used. Instead the
// provider reads the static export ZIPs listed in lastupdate.txt, backfilling
// the previous 24 hours on first call and only fetching new files afterwards.
package gdelt

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"math"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

const (
	defaultBase     = "https://data.gdeltproject.org/gdeltv2"
	defaultBackfill = 96 // 24 h at 15-minute steps
	maxConcurrent   = 6
	maxEvents       = 4000
	bufferTTL       = 72 * time.Hour
)

// Column indices (0-based) in the GDELT 2.0 export CSV.
const (
	colGlobalEventID = 0
	colEventRootCode = 28
	colNumMentions   = 31
	colNumSources    = 32
	colActionGeoType = 51
	colActionGeoFull = 52
	colActionGeoCC   = 53
	colActionGeoLat  = 56
	colActionGeoLon  = 57
	colDateAdded     = 59
	colSourceURL     = 60
)

type Provider struct {
	hc       *httpx.Client
	base     string
	backfill int
	now      func() time.Time

	mu        sync.Mutex
	events    map[string]*event
	urlIdx    map[string]string // SOURCEURL → GLOBALEVENTID
	sigIdx    map[string]string // dedup signature → GLOBALEVENTID
	processed map[string]bool   // file names already downloaded
}

// event is a candidate GeoEvent plus the bookkeeping needed for deduplication
// and the rolling-buffer cap.
type event struct {
	ev       market.GeoEvent
	mentions int
	urlKey   string
	sigKey   string
}

func New(hc *httpx.Client) *Provider {
	return &Provider{
		hc:        hc,
		base:      defaultBase,
		backfill:  defaultBackfill,
		now:       time.Now,
		events:    map[string]*event{},
		urlIdx:    map[string]string{},
		sigIdx:    map[string]string{},
		processed: map[string]bool{},
	}
}

func (p *Provider) Name() string { return "gdelt" }

var _ market.EventFeedProvider = (*Provider)(nil)

// Events refreshes the rolling buffer from any new GDELT export files and
// returns buffered events at or after since, newest first. It holds the
// provider mutex for the whole call: the service layer caches the result per
// provider, so concurrent callers are rare and correctness wins over latency.
func (p *Provider) Events(ctx context.Context, since time.Time) ([]market.GeoEvent, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()

	if err := p.refresh(ctx); err != nil {
		return nil, err
	}
	p.prune(p.now().UTC())

	out := make([]market.GeoEvent, 0, len(p.events))
	for _, e := range p.events {
		if e.ev.Time.Before(since) {
			continue
		}
		out = append(out, e.ev)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time.After(out[j].Time) })
	return out, nil
}

// refresh downloads and ingests any export files from the last 24 hours that
// have not been processed yet. A failure to reach lastupdate.txt is fatal;
// an individual file that 404s (not published yet) or fails to parse is
// skipped without failing the whole refresh.
func (p *Provider) refresh(ctx context.Context) error {
	lu, err := p.hc.Get(ctx, httpx.Request{URL: p.base + "/lastupdate.txt"})
	if err != nil {
		return fmt.Errorf("gdelt lastupdate: %w", err)
	}
	latestURL, err := parseLastUpdate(lu)
	if err != nil {
		return err
	}
	latest, err := fileTimestamp(latestURL)
	if err != nil {
		return err
	}

	var todo []time.Time
	for _, t := range backfillTimes(latest, p.backfill) {
		if !p.processed[fileName(t)] {
			todo = append(todo, t)
		}
	}
	if len(todo) == 0 {
		return nil
	}

	type res struct {
		name     string
		evs      []*event
		notFound bool
		failed   bool
	}
	results := make(chan res, len(todo))
	sem := make(chan struct{}, maxConcurrent)
	var wg sync.WaitGroup
	for _, t := range todo {
		wg.Add(1)
		go func(t time.Time) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			name := fileName(t)
			body, err := p.hc.Get(ctx, httpx.Request{URL: p.base + "/" + name})
			if err != nil {
				results <- res{name: name, notFound: errors.Is(err, market.ErrNotFound), failed: !errors.Is(err, market.ErrNotFound)}
				return
			}
			rows, err := parseZip(body)
			if err != nil {
				results <- res{name: name, failed: true}
				return
			}
			evs := make([]*event, 0, len(rows))
			for _, r := range rows {
				if e, ok := mapRow(r); ok {
					evs = append(evs, e)
				}
			}
			results <- res{name: name, evs: evs}
		}(t)
	}
	go func() { wg.Wait(); close(results) }()

	for r := range results {
		switch {
		case r.notFound:
			p.processed[r.name] = true // never published; do not retry
		case r.failed:
			// transient failure: leave unprocessed to retry next call
		default:
			p.processed[r.name] = true
			for _, e := range r.evs {
				p.insert(e)
			}
		}
	}
	return nil
}

// prune drops events older than bufferTTL and trims the buffer to maxEvents,
// evicting the lowest-mention events first.
func (p *Provider) prune(now time.Time) {
	cutoff := now.Add(-bufferTTL)
	for id, e := range p.events {
		if e.ev.Time.Before(cutoff) {
			p.evict(id)
		}
	}
	if len(p.events) <= maxEvents {
		return
	}
	ids := make([]string, 0, len(p.events))
	for id := range p.events {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := p.events[ids[i]], p.events[ids[j]]
		if a.mentions != b.mentions {
			return a.mentions < b.mentions
		}
		return ids[i] < ids[j]
	})
	for _, id := range ids {
		if len(p.events) <= maxEvents {
			break
		}
		p.evict(id)
	}
}

// insert adds a candidate event, enforcing the two dedup keys (one event per
// SOURCEURL and per root-code/location/day signature). On a collision the
// higher-mention event wins; ties keep the first-seen event.
func (p *Provider) insert(e *event) {
	id := strings.TrimPrefix(e.ev.ID, "gdelt:")
	if _, ok := p.events[id]; ok {
		return
	}
	if other, ok := p.urlIdx[e.urlKey]; ok {
		if p.events[other] != nil && p.events[other].mentions >= e.mentions {
			return
		}
		p.evict(other)
	}
	if other, ok := p.sigIdx[e.sigKey]; ok {
		if p.events[other] != nil && p.events[other].mentions >= e.mentions {
			return
		}
		p.evict(other)
	}
	p.events[id] = e
	p.urlIdx[e.urlKey] = id
	p.sigIdx[e.sigKey] = id
}

func (p *Provider) evict(id string) {
	e := p.events[id]
	if e == nil {
		return
	}
	if p.urlIdx[e.urlKey] == id {
		delete(p.urlIdx, e.urlKey)
	}
	if p.sigIdx[e.sigKey] == id {
		delete(p.sigIdx, e.sigKey)
	}
	delete(p.events, id)
}

// mapRow converts one CSV row into a candidate event, applying the quality
// and precision filters. Rows that should be discarded return ok == false.
func mapRow(row []string) (*event, bool) {
	if len(row) <= colSourceURL {
		return nil, false
	}
	root := row[colEventRootCode]
	kind, sev, label, ok := rootMeta(root)
	if !ok {
		return nil, false
	}
	// Drop rows with no usable coordinates.
	lat, err := strconv.ParseFloat(row[colActionGeoLat], 64)
	if err != nil {
		return nil, false
	}
	lon, err := strconv.ParseFloat(row[colActionGeoLon], 64)
	if err != nil {
		return nil, false
	}
	// Drop country-level-only events: ActionGeo_Type 1 is too imprecise.
	if row[colActionGeoType] == "1" {
		return nil, false
	}
	mentions, _ := strconv.Atoi(row[colNumMentions])
	sources, _ := strconv.Atoi(row[colNumSources])
	if sources < 2 && mentions < 5 {
		return nil, false
	}
	t, err := time.Parse("20060102150405", row[colDateAdded])
	if err != nil {
		return nil, false
	}
	t = t.UTC()

	url := row[colSourceURL]
	return &event{
		mentions: mentions,
		urlKey:   url,
		sigKey:   sigKey(root, lat, lon, t),
		ev: market.GeoEvent{
			ID:         "gdelt:" + row[colGlobalEventID],
			Kind:       kind,
			Title:      label + " — " + cleanPlace(row[colActionGeoFull]),
			Time:       t,
			Lat:        lat,
			Lon:        lon,
			Country:    market.FIPSToISO2[row[colActionGeoCC]],
			Severity:   sev,
			URL:        url,
			Source:     "gdelt",
			Unverified: true,
		},
	}, true
}

// rootMeta maps a CAMEO EventRootCode to kind, severity and a display label.
func rootMeta(root string) (kind, sev, label string, ok bool) {
	switch root {
	case "14":
		return "protest", "low", "Protest", true
	case "18":
		return "conflict", "medium", "Assault", true
	case "19":
		return "conflict", "medium", "Armed clash", true
	case "20":
		return "conflict", "high", "Mass violence", true
	default:
		return "", "", "", false
	}
}

// sigKey deduplicates events of the same root code at the same rounded
// location on the same UTC day.
func sigKey(root string, lat, lon float64, t time.Time) string {
	return fmt.Sprintf("%s:%d:%d:%s", root, round1(lat), round1(lon), t.Format("20060102"))
}

func round1(v float64) int64 { return int64(math.Round(v * 10)) }

// parseLastUpdate extracts the export-file URL from lastupdate.txt line 1.
func parseLastUpdate(data []byte) (string, error) {
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		if u := fields[2]; strings.Contains(u, ".export.CSV.zip") {
			return u, nil
		}
	}
	return "", fmt.Errorf("gdelt lastupdate: no export line")
}

// fileTimestamp extracts the YYYYMMDDHHMMSS timestamp from an export URL.
func fileTimestamp(u string) (time.Time, error) {
	base := path.Base(u)
	ts := strings.SplitN(base, ".", 2)[0]
	t, err := time.Parse("20060102150405", ts)
	if err != nil {
		return time.Time{}, fmt.Errorf("gdelt timestamp %q: %w", ts, err)
	}
	return t.UTC(), nil
}

func fileName(t time.Time) string {
	return t.Format("20060102150405") + ".export.CSV.zip"
}

// backfillTimes returns the n most recent 15-minute file timestamps, ending
// at latest.
func backfillTimes(latest time.Time, n int) []time.Time {
	out := make([]time.Time, 0, n)
	t := latest
	for i := 0; i < n; i++ {
		out = append(out, t)
		t = t.Add(-15 * time.Minute)
	}
	return out
}

// parseZip reads a GDELT export ZIP entirely in memory and returns its CSV
// rows (tab-separated, no header).
func parseZip(data []byte) ([][]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("gdelt zip: %w", err)
	}
	var out [][]string
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		cr := csv.NewReader(rc)
		cr.Comma = '\t'
		cr.FieldsPerRecord = -1
		cr.LazyQuotes = true
		rows, err := cr.ReadAll()
		rc.Close()
		if err != nil {
			return nil, fmt.Errorf("gdelt csv: %w", err)
		}
		out = append(out, rows...)
	}
	return out, nil
}

// cleanPlace tidies GDELT place names: drops the "(general)" qualifier and a
// repeated trailing country — "Dnipro, Ukraine (general), Ukraine" →
// "Dnipro, Ukraine".
func cleanPlace(s string) string {
	s = strings.ReplaceAll(s, " (general)", "")
	parts := strings.Split(s, ", ")
	out := parts[:0]
	for i, p := range parts {
		if i > 0 && strings.EqualFold(p, parts[i-1]) {
			continue
		}
		out = append(out, p)
	}
	return strings.Join(out, ", ")
}
