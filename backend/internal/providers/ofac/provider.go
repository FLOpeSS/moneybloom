// Package ofac adapts the US Treasury OFAC SDN sanctions list (keyless CSV
// downloads) to market.SanctionsProvider. The three CSVs are downloaded
// concurrently, parsed, and indexed in memory (rebuilt every 24 h).
package ofac

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

// defaultBase is the current export endpoint. The legacy
// https://www.treasury.gov/ofac/downloads/*.csv URLs now redirect here.
const defaultBase = "https://sanctionslistservice.ofac.treas.gov/api/PublicationPreview/exports"

const indexTTL = 24 * time.Hour

const maxRemarks = 240

// Provider implements market.SanctionsProvider.
type Provider struct {
	hc   *httpx.Client
	base string

	mu  sync.Mutex
	idx *index
}

func New(hc *httpx.Client) *Provider { return &Provider{hc: hc, base: defaultBase} }

func (p *Provider) Name() string { return "ofac" }

var _ market.SanctionsProvider = (*Provider)(nil)

// record is one SDN designation plus its aliases (from alt.csv) and the full
// remarks text (kept for nationality/citizen extraction before trimming).
type record struct {
	entry   market.SanctionEntry
	aliases []string
	flag    string // vessel flag country name, for vessels
	remarks string // full remarks, pre-trim
}

// index is the immutable in-memory snapshot built from the three CSVs.
type index struct {
	builtAt   time.Time
	entries   []record
	byCountry map[string]*market.CountrySanctions
}

func (p *Provider) sdnURL() string { return p.base + "/SDN.CSV" }
func (p *Provider) addURL() string { return p.base + "/ADD.CSV" }
func (p *Provider) altURL() string { return p.base + "/ALT.CSV" }

// index returns the current snapshot, rebuilding it when it is older than
// indexTTL. A failed refresh falls back to the previous snapshot.
func (p *Provider) index(ctx context.Context) (*index, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.idx != nil && time.Since(p.idx.builtAt) < indexTTL {
		return p.idx, nil
	}
	ni, err := p.build(ctx)
	if err != nil {
		if p.idx != nil {
			return p.idx, nil
		}
		return nil, err
	}
	p.idx = ni
	return ni, nil
}

// build downloads all three CSVs concurrently and constructs a fresh index.
func (p *Provider) build(ctx context.Context) (*index, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	names := []string{"sdn", "add", "alt"}
	urls := []string{p.sdnURL(), p.addURL(), p.altURL()}
	bodies := make([][]byte, len(urls))
	errs := make([]error, len(urls))
	var wg sync.WaitGroup
	for i, u := range urls {
		wg.Add(1)
		go func(i int, u string) {
			defer wg.Done()
			bodies[i], errs[i] = p.hc.Get(ctx, httpx.Request{URL: u})
		}(i, u)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			return nil, fmt.Errorf("ofac %s: %w", names[i], err)
		}
	}

	recs, byNum, err := parseSDN(bytes.NewReader(bodies[0]))
	if err != nil {
		return nil, fmt.Errorf("ofac sdn: %w", err)
	}

	countries := map[int]map[string]bool{}
	addCountries(bytes.NewReader(bodies[1]), byNum, countries)
	aliases := map[int][]string{}
	addAliases(bytes.NewReader(bodies[2]), byNum, aliases)

	now := time.Now().UTC()
	for i := range recs {
		rec := &recs[i]
		set := countries[rec.entry.ID]
		if set == nil {
			set = map[string]bool{}
		}
		for _, c := range countriesFromRemarks(rec.remarks) {
			set[c] = true
		}
		if rec.entry.Type == "vessel" {
			if c := flagCountry(rec.flag); c != "" {
				set[c] = true
			}
		}
		rec.entry.Countries = sortedKeys(set)
		rec.aliases = aliases[rec.entry.ID]
	}

	return &index{
		builtAt:   now,
		entries:   recs,
		byCountry: buildByCountry(recs, now),
	}, nil
}

// SanctionsByCountry returns a summary per ISO2 country.
func (p *Provider) SanctionsByCountry(ctx context.Context) (map[string]*market.CountrySanctions, error) {
	idx, err := p.index(ctx)
	if err != nil {
		return nil, err
	}
	return idx.byCountry, nil
}

// SearchSanctions finds designations whose name (or alias) matches q,
// ranked exact > prefix > word-prefix > substring.
func (p *Provider) SearchSanctions(ctx context.Context, q string, limit int) ([]market.SanctionEntry, error) {
	idx, err := p.index(ctx)
	if err != nil {
		return nil, err
	}
	q = strings.TrimSpace(q)
	if q == "" || limit <= 0 {
		return []market.SanctionEntry{}, nil
	}
	lq := strings.ToLower(q)
	type hit struct {
		rank  int
		entry market.SanctionEntry
	}
	var hits []hit
	for _, rec := range idx.entries {
		r, ok := rankMatch(lq, rec)
		if !ok {
			continue
		}
		hits = append(hits, hit{r, rec.entry})
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].rank != hits[j].rank {
			return hits[i].rank < hits[j].rank
		}
		if a, b := strings.ToLower(hits[i].entry.Name), strings.ToLower(hits[j].entry.Name); a != b {
			return a < b
		}
		return hits[i].entry.ID < hits[j].entry.ID
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]market.SanctionEntry, len(hits))
	for i, h := range hits {
		out[i] = h.entry
	}
	return out, nil
}

// parseSDN reads the SDN CSV (no header) into records keyed by ent_num. The
// returned map is ent_num → slice index (not a pointer, so it stays valid as
// the slice is built).
func parseSDN(r io.Reader) ([]record, map[int]int, error) {
	cr := csv.NewReader(r)
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	var recs []record
	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		if len(row) < 12 {
			continue
		}
		num, err := strconv.Atoi(strings.TrimSpace(row[0]))
		if err != nil || num <= 0 {
			continue
		}
		remarks := strings.TrimSpace(row[11])
		recs = append(recs, record{
			entry: market.SanctionEntry{
				ID:       num,
				Name:     strings.TrimSpace(row[1]),
				Type:     entityType(row[2]),
				Programs: splitPrograms(row[3]),
				Remarks:  truncate(collapse(remarks), maxRemarks),
			},
			flag:    strings.TrimSpace(row[9]),
			remarks: remarks,
		})
	}
	byNum := make(map[int]int, len(recs))
	for i, rec := range recs {
		byNum[rec.entry.ID] = i
	}
	return recs, byNum, nil
}

// addCountries folds the address CSV into a set of ISO2 codes per ent_num.
func addCountries(r io.Reader, byNum map[int]int, countries map[int]map[string]bool) {
	cr := csv.NewReader(r)
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(row) < 5 {
			continue
		}
		num, err := strconv.Atoi(strings.TrimSpace(row[0]))
		if err != nil {
			continue
		}
		if _, ok := byNum[num]; !ok {
			continue
		}
		if code := market.CountryCodeByName(strings.TrimSpace(row[4])); code != "" {
			if countries[num] == nil {
				countries[num] = map[string]bool{}
			}
			countries[num][code] = true
		}
	}
}

// addAliases folds the alt CSV into the alias list per ent_num.
func addAliases(r io.Reader, byNum map[int]int, aliases map[int][]string) {
	cr := csv.NewReader(r)
	cr.LazyQuotes = true
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	for {
		row, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil || len(row) < 4 {
			continue
		}
		num, err := strconv.Atoi(strings.TrimSpace(row[0]))
		if err != nil {
			continue
		}
		if _, ok := byNum[num]; !ok {
			continue
		}
		alt := strings.TrimSpace(row[3])
		if alt == "" || alt == "-0-" {
			continue
		}
		aliases[num] = append(aliases[num], alt)
	}
}

// entityType maps the SDN_Type column to the market type; "-0-" means entity.
func entityType(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "individual":
		return "individual"
	case "vessel":
		return "vessel"
	case "aircraft":
		return "aircraft"
	default:
		return "entity"
	}
}

// splitPrograms splits a program list like "SDGT] [IRGC" into ["SDGT","IRGC"],
// trimming any stray brackets.
func splitPrograms(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" || s == "-0-" {
		return nil
	}
	parts := strings.Split(s, "] [")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.Trim(strings.TrimSpace(p), "[]")
		if p != "" && p != "-0-" {
			out = append(out, p)
		}
	}
	return out
}

// flagCountry resolves a vessel flag ("Iran" or "Flag Iran") to ISO2.
func flagCountry(flag string) string {
	flag = strings.TrimSpace(flag)
	if flag == "" || flag == "-0-" {
		return ""
	}
	if rest, ok := strings.CutPrefix(strings.ToLower(flag), "flag "); ok {
		flag = rest
	}
	return market.CountryCodeByName(flag)
}

// natCitRe matches "nationality X" / "citizen X" phrases (case-insensitive),
// with an optional "possibly" qualifier and a multi-word country name.
var natCitRe = regexp.MustCompile(`(?i)\b(nationality|citizen)\b\s+(?:possibly\s+)?([A-Za-z]+(?:[ ']+[A-Za-z]+)*)`)

// countriesFromRemarks extracts ISO2 codes from nationality/citizen phrases.
func countriesFromRemarks(remarks string) []string {
	var out []string
	for _, m := range natCitRe.FindAllStringSubmatch(remarks, -1) {
		if code := market.CountryCodeByName(m[2]); code != "" {
			out = append(out, code)
		}
	}
	return out
}

// buildByCountry aggregates every record into a per-country summary.
func buildByCountry(recs []record, now time.Time) map[string]*market.CountrySanctions {
	type agg struct {
		total, entities, individuals, vessels, aircraft int
		progs                                           map[string]int
		sample                                          []market.SanctionEntry
	}
	aggs := map[string]*agg{}
	for _, rec := range recs {
		for _, code := range rec.entry.Countries {
			a := aggs[code]
			if a == nil {
				a = &agg{progs: map[string]int{}}
				aggs[code] = a
			}
			a.total++
			switch rec.entry.Type {
			case "entity":
				a.entities++
			case "individual":
				a.individuals++
			case "vessel":
				a.vessels++
			case "aircraft":
				a.aircraft++
			}
			for _, prog := range rec.entry.Programs {
				a.progs[prog]++
			}
			a.sample = append(a.sample, rec.entry)
		}
	}
	out := make(map[string]*market.CountrySanctions, len(aggs))
	for code, a := range aggs {
		out[code] = &market.CountrySanctions{
			Country:     code,
			Total:       a.total,
			Entities:    a.entities,
			Individuals: a.individuals,
			Vessels:     a.vessels,
			Aircraft:    a.aircraft,
			Programs:    topPrograms(a.progs, 15),
			Sample:      sampleEntries(a.sample, 50),
			Source:      "ofac",
			FetchedAt:   now,
		}
	}
	return out
}

// topPrograms returns the n most frequent programs, ties broken by name.
func topPrograms(progs map[string]int, n int) []market.NameCount {
	out := make([]market.NameCount, 0, len(progs))
	for p, c := range progs {
		out = append(out, market.NameCount{Name: p, Count: c})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > n {
		out = out[:n]
	}
	return out
}

// sampleEntries orders a country's sample: non-individuals first, then
// individuals, each alphabetical by name.
func sampleEntries(entries []market.SanctionEntry, n int) []market.SanctionEntry {
	first := make([]market.SanctionEntry, 0, len(entries))
	ind := make([]market.SanctionEntry, 0, len(entries))
	for _, e := range entries {
		if e.Type == "individual" {
			ind = append(ind, e)
		} else {
			first = append(first, e)
		}
	}
	sortEntries(first)
	sortEntries(ind)
	first = append(first, ind...)
	if len(first) > n {
		first = first[:n]
	}
	return first
}

func sortEntries(es []market.SanctionEntry) {
	sort.Slice(es, func(i, j int) bool {
		if a, b := strings.ToLower(es[i].Name), strings.ToLower(es[j].Name); a != b {
			return a < b
		}
		return es[i].ID < es[j].ID
	})
}

// rankMatch scores a record against lq: 0 exact, 1 prefix, 2 word-prefix,
// 3 substring. It considers the primary name and every alias.
func rankMatch(lq string, rec record) (int, bool) {
	best := -1
	consider := func(name string) {
		name = strings.ToLower(name)
		if name == "" {
			return
		}
		var r int
		switch {
		case name == lq:
			r = 0
		case strings.HasPrefix(name, lq):
			r = 1
		case hasWordPrefix(name, lq):
			r = 2
		case strings.Contains(name, lq):
			r = 3
		default:
			return
		}
		if best == -1 || r < best {
			best = r
		}
	}
	consider(rec.entry.Name)
	for _, a := range rec.aliases {
		consider(a)
	}
	if best == -1 {
		return 0, false
	}
	return best, true
}

func hasWordPrefix(name, lq string) bool {
	for _, w := range strings.Fields(name) {
		if strings.HasPrefix(w, lq) {
			return true
		}
	}
	return false
}

func sortedKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// collapse turns any run of whitespace into single spaces.
func collapse(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// truncate cuts s to at most max runes, snapping back to a word boundary.
func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	r = r[:max]
	for i := len(r) - 1; i >= 0; i-- {
		if r[i] == ' ' {
			r = r[:i]
			break
		}
	}
	return strings.TrimSpace(string(r)) + "…"
}
