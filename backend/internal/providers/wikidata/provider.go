// Package wikidata adapts Wikidata (SPARQL) + Wikipedia (REST summary) to
// market.CountryProfileProvider. Keyless; requests must carry a descriptive User-Agent.
package wikidata

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

const (
	defaultSparql = "https://query.wikidata.org/sparql"
	defaultWiki   = "https://en.wikipedia.org/api/rest_v1/page/summary"

	// ua is the descriptive User-Agent Wikidata asks keyless clients to send.
	ua = "MoneyBloom/0.1 (local research tool)"
)

// Provider implements market.CountryProfileProvider.
type Provider struct {
	hc     *httpx.Client
	sparql string
	wiki   string
}

func New(hc *httpx.Client) *Provider {
	return &Provider{hc: hc, sparql: defaultSparql, wiki: defaultWiki}
}

// now is the clock used to split elections into last vs next; tests override
// it for determinism.
var now = time.Now

func (p *Provider) Name() string { return "wikidata" }

var _ market.CountryProfileProvider = (*Provider)(nil)

// notableMemberships maps the Wikidata Q-id of an organisation a country may
// belong to (via P463) to a clean display name. Only these are surfaced.
var notableMemberships = map[string]string{
	"Q1065":    "UN",
	"Q458":     "EU",
	"Q7184":    "NATO",
	"Q1764511": "G7",
	"Q19771":   "G20",
	"Q41550":   "OECD",
	"Q7795":    "OPEC",
	"Q243630":  "BRICS",
	"Q7768":    "ASEAN",
	"Q7159":    "African Union",
	"Q4264":    "Mercosur",
	"Q7785":    "Commonwealth",
	"Q7172":    "Arab League",
	"Q485207":  "SCO",
	"Q217172":  "GCC",
	"Q123759":  "OAS",
	"Q8908":    "Council of Europe",
	"Q1969730": "Schengen Area",
	"Q7825":    "WTO",
}

// The three SPARQL queries are split so that multi-valued properties (borders,
// memberships, and — inside the scalar query — population history) never
// multiply rows with unrelated data. %s is the ISO2 code.
const (
	scalarQuery = `SELECT ?c ?cLabel ?officialNameEn ?officialName ?capitalLabel ?hosLabel ?hogLabel ?govLabel ?langLabel ?currencyLabel ?callingCode ?tldLabel ?drivingLabel ?tzLabel ?flag ?coord ?area ?article ?population ?popDate WHERE {
  ?c wdt:P297 "%s" .
  OPTIONAL { ?c wdt:P1448 ?officialNameEn . FILTER(lang(?officialNameEn) = "en") }
  OPTIONAL { ?c wdt:P1448 ?officialName . }
  OPTIONAL { ?c wdt:P36 ?capital . }
  OPTIONAL { ?c p:P35 ?hosSt . ?hosSt ps:P35 ?hos . FILTER NOT EXISTS { ?hosSt pq:P582 ?hosEnd } }
  OPTIONAL { ?c p:P6 ?hogSt . ?hogSt ps:P6 ?hog . FILTER NOT EXISTS { ?hogSt pq:P582 ?hogEnd } }
  OPTIONAL { ?c p:P122 ?govSt . ?govSt ps:P122 ?gov . FILTER NOT EXISTS { ?govSt pq:P582 ?govEnd } }
  OPTIONAL { ?c wdt:P37 ?lang . }
  OPTIONAL { ?c wdt:P38 ?currency . }
  OPTIONAL { ?c wdt:P474 ?callingCode . }
  OPTIONAL { ?c wdt:P78 ?tld . }
  OPTIONAL { ?c wdt:P1622 ?driving . }
  OPTIONAL { ?c wdt:P421 ?tz . }
  OPTIONAL { ?c wdt:P41 ?flag . }
  OPTIONAL { ?c wdt:P625 ?coord . }
  OPTIONAL { ?c wdt:P2046 ?area . }
  OPTIONAL { ?article schema:about ?c ; schema:isPartOf <https://en.wikipedia.org/> . }
  OPTIONAL { ?c p:P1082 ?pStmt . ?pStmt ps:P1082 ?population . OPTIONAL { ?pStmt pq:P585 ?popDate . } }
  SERVICE wikibase:label { bd:serviceParam wikibase:language "en,mul,es,fr,pt,de,it,ru,ar,zh". }
} LIMIT 1000`

	bordersQuery = `SELECT ?nLabel ?iso2 WHERE {
  ?c wdt:P297 "%s" .
  ?c wdt:P47 ?n .
  OPTIONAL { ?n wdt:P297 ?iso2 . }
  SERVICE wikibase:label { bd:serviceParam wikibase:language "en,mul,es,fr,pt,de,it,ru,ar,zh". }
} LIMIT 200`

	membershipsQuery = `SELECT ?m WHERE {
  ?c wdt:P297 "%s" .
  ?c wdt:P463 ?m .
} LIMIT 500`

	// politicsQuery fills the politics section (legislature, ruling parties,
	// national elections). It is templated with the country QID (not the ISO2
	// code) so the election join ?e wdt:P17 ?c is bound to a constant and the
	// query service can answer in well under a second. Election classes use an
	// explicit VALUES list (subclass traversal over P31/P279* is too slow):
	// presidential election Q858439, legislative election Q2618461,
	// general election Q1076105. National elections are those whose P17 is the
	// country and whose P1001 (applies to jurisdiction) is absent or the country
	// itself — this drops sub-national (state/province) elections.
	politicsQuery = `SELECT ?legLabel ?partyLabel ?electLabel ?electDate ?electPrec ?electArticle WHERE {
  VALUES ?c { wd:%s } .
  OPTIONAL { ?c wdt:P194 ?leg . ?leg rdfs:label ?legLabel . FILTER(lang(?legLabel) = "en") }
  OPTIONAL { { ?c wdt:P35 ?leader } UNION { ?c wdt:P6 ?leader } . ?leader wdt:P102 ?party . ?party rdfs:label ?partyLabel . FILTER(lang(?partyLabel) = "en") }
  OPTIONAL {
    VALUES ?class { wd:Q858439 wd:Q2618461 wd:Q1076105 }
    ?e wdt:P31 ?class .
    ?e wdt:P17 ?c .
    OPTIONAL { ?e wdt:P1001 ?j . }
    FILTER (!BOUND(?j) || ?j = ?c)
    ?e p:P585 ?st .
    ?st psv:P585 ?t .
    ?t wikibase:timeValue ?electDate ; wikibase:timePrecision ?electPrec .
    OPTIONAL { ?e rdfs:label ?electLabel . FILTER(lang(?electLabel) = "en") }
    OPTIONAL { ?electArticle schema:about ?e ; schema:isPartOf <https://en.wikipedia.org/> . }
  }
} LIMIT 1000`
)

type sparqlResult struct {
	Head struct {
		Vars []string `json:"vars"`
	} `json:"head"`
	Results struct {
		Bindings []bindings `json:"bindings"`
	} `json:"results"`
}

type binding struct {
	Type  string `json:"type"`
	Value string `json:"value"`
	Lang  string `json:"xml:lang"`
}

type bindings map[string]binding

func (b bindings) get(name string) string {
	if v, ok := b[name]; ok {
		return v.Value
	}
	return ""
}

// CountryProfile returns the fact sheet for one country. Unknown ISO2 codes
// (or non-countries such as "XM") return market.ErrNotFound.
func (p *Provider) CountryProfile(ctx context.Context, c market.Country) (*market.CountryProfile, error) {
	code := strings.ToUpper(strings.TrimSpace(c.Code))
	if !validISO2(code) {
		return nil, market.ErrUnsupported
	}

	var (
		scalars, borders, members *sparqlResult
		errs                      [3]error
	)
	var wg sync.WaitGroup
	wg.Add(3)
	go func() { defer wg.Done(); scalars, errs[0] = p.query(ctx, fmt.Sprintf(scalarQuery, code)) }()
	go func() { defer wg.Done(); borders, errs[1] = p.query(ctx, fmt.Sprintf(bordersQuery, code)) }()
	go func() { defer wg.Done(); members, errs[2] = p.query(ctx, fmt.Sprintf(membershipsQuery, code)) }()
	wg.Wait()

	// The scalar query is authoritative: it also carries the country label, so
	// its failure (or an empty result) decides existence.
	if errs[0] != nil {
		return nil, errs[0]
	}
	if scalars == nil || len(scalars.Results.Bindings) == 0 {
		return nil, market.ErrNotFound
	}

	prof := p.buildProfile(code, c.Name, scalars)

	// Borders and memberships are best-effort; a failed sub-query just leaves
	// those sections empty.
	if errs[1] == nil && borders != nil {
		prof.Borders = parseBorders(borders)
	}
	if errs[2] == nil && members != nil {
		prof.Memberships = parseMemberships(members)
	}

	// Politics (a 4th SPARQL query, keyed by the country QID) and the Wikipedia
	// summary are both best-effort and independent, so run them concurrently.
	qid := countryQID(scalars)
	var (
		politics *sparqlResult
		polErr   error
		summary  string
		page     string
		hasTitle bool
	)
	var wg2 sync.WaitGroup
	if qid != "" {
		wg2.Add(1)
		go func() {
			defer wg2.Done()
			politics, polErr = p.query(ctx, fmt.Sprintf(politicsQuery, qid))
		}()
	}
	if title, ok := articleTitle(prof.WikipediaURL); ok {
		hasTitle = true
		wg2.Add(1)
		go func() {
			defer wg2.Done()
			summary, page = p.summary(ctx, title)
		}()
	}
	wg2.Wait()

	if hasTitle && summary != "" {
		prof.Summary = summary
		prof.WikipediaURL = page
	}
	if polErr == nil && politics != nil {
		legislature, parties, last, next := parsePolitics(politics, now().UTC())
		prof.Legislature = legislature
		prof.RulingParties = parties
		prof.LastElection = last
		prof.NextElection = next
	}

	return prof, nil
}

// buildProfile reduces the scalar-query rows (one per population statement ×
// multi-valued property) into a single CountryProfile. Population picks the
// statement with the latest point-in-time qualifier.
func (p *Provider) buildProfile(code, fallbackName string, res *sparqlResult) *market.CountryProfile {
	prof := &market.CountryProfile{Code: code, Source: p.Name()}

	var officialEn, officialAny string
	var popVal int64
	var popDate time.Time
	var hasPop bool

	govs := stringSet{}
	langs := stringSet{}
	currs := stringSet{}
	tzs := stringSet{}

	for _, row := range res.Results.Bindings {
		if prof.Name == "" {
			prof.Name = row.get("cLabel")
		}
		if officialEn == "" {
			officialEn = row.get("officialNameEn")
		}
		if officialAny == "" {
			officialAny = row.get("officialName")
		}
		if prof.Capital == "" {
			prof.Capital = label(row.get("capitalLabel"))
		}
		if prof.HeadOfState == "" {
			prof.HeadOfState = label(row.get("hosLabel"))
		}
		if prof.HeadOfGovernment == "" {
			prof.HeadOfGovernment = label(row.get("hogLabel"))
		}
		if prof.CallingCode == "" {
			prof.CallingCode = row.get("callingCode")
		}
		if prof.TLD == "" {
			prof.TLD = row.get("tldLabel")
		}
		if prof.DrivingSide == "" {
			prof.DrivingSide = drivingSide(row.get("drivingLabel"))
		}
		if prof.FlagURL == "" {
			prof.FlagURL = normalizeFlag(row.get("flag"))
		}
		if prof.WikipediaURL == "" {
			prof.WikipediaURL = row.get("article")
		}
		if prof.Lat == 0 && prof.Lon == 0 {
			prof.Lat, prof.Lon = parseCoord(row.get("coord"))
		}
		if prof.AreaKm2 == 0 {
			prof.AreaKm2 = parseFloat(row.get("area"))
		}
		if g := label(row.get("govLabel")); g != "" {
			govs.add(g)
		}
		if l := label(row.get("langLabel")); l != "" {
			langs.add(l)
		}
		if cu := row.get("currencyLabel"); cu != "" {
			currs.add(cu)
		}
		if tz := row.get("tzLabel"); tz != "" && !isQID(tz) {
			tzs.add(tz)
		}
		if pv := row.get("population"); pv != "" {
			if v, err := strconv.ParseFloat(pv, 64); err == nil {
				d := time.Time{}
				if ds := row.get("popDate"); ds != "" {
					if t, err := time.Parse(time.RFC3339, ds); err == nil {
						d = t
					}
				}
				if !hasPop || d.After(popDate) {
					popVal, popDate, hasPop = int64(v), d, true
				}
			}
		}
	}

	if prof.Name == "" {
		prof.Name = fallbackName
	}
	prof.OfficialName = officialEn
	if prof.OfficialName == "" {
		prof.OfficialName = officialAny
	}
	prof.Government = strings.Join(govs.sorted(), ", ")
	prof.Languages = langs.sorted()
	prof.Currencies = currs.sorted()
	prof.TimeZones = tzs.sorted()
	if hasPop {
		prof.Population = popVal
	}

	return prof
}

func (p *Provider) query(ctx context.Context, q string) (*sparqlResult, error) {
	u := p.sparql + "?format=json&query=" + url.QueryEscape(q)
	var out sparqlResult
	err := p.hc.GetJSON(ctx, httpx.Request{
		URL: u,
		Headers: map[string]string{
			"User-Agent": ua,
			"Accept":     "application/sparql-results+json",
		},
	}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// summary fetches the Wikipedia lead; any error yields empty strings and is
// tolerated by the caller.
func (p *Provider) summary(ctx context.Context, title string) (summary, page string) {
	u := p.wiki + "/" + url.PathEscape(title)
	var s struct {
		Extract string `json:"extract"`
		Content struct {
			Desktop struct {
				Page string `json:"page"`
			} `json:"desktop"`
		} `json:"content_urls"`
	}
	if err := p.hc.GetJSON(ctx, httpx.Request{URL: u, Headers: map[string]string{"User-Agent": ua}}, &s); err != nil {
		return "", ""
	}
	return s.Extract, s.Content.Desktop.Page
}

// stringSet accumulates distinct values with a deterministic sorted order.
type stringSet map[string]struct{}

func (s stringSet) add(v string) { s[v] = struct{}{} }

func (s stringSet) sorted() []string {
	out := make([]string, 0, len(s))
	for v := range s {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

func validISO2(code string) bool {
	if len(code) != 2 {
		return false
	}
	for i := 0; i < 2; i++ {
		if code[i] < 'A' || code[i] > 'Z' {
			return false
		}
	}
	return true
}

// isQID reports whether a label-service value is really a fallback entity id
// (an item with no English label), e.g. "Q5390".
func isQID(s string) bool {
	if len(s) < 2 || s[0] != 'Q' {
		return false
	}
	for _, r := range s[1:] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func drivingSide(label string) string {
	switch {
	case strings.Contains(label, "left"):
		return "left"
	case strings.Contains(label, "right"):
		return "right"
	}
	return ""
}

// normalizeFlag rewrites an http Commons Special:FilePath URL to https.
func normalizeFlag(u string) string {
	if strings.HasPrefix(u, "http://") {
		return "https://" + strings.TrimPrefix(u, "http://")
	}
	return u
}

// parseCoord parses the GeoSPARQL WKT literal "Point(lon lat)".
func parseCoord(s string) (lat, lon float64) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "Point(") || !strings.HasSuffix(s, ")") {
		return 0, 0
	}
	inner := strings.TrimSpace(s[len("Point(") : len(s)-1])
	parts := strings.Fields(inner)
	if len(parts) != 2 {
		return 0, 0
	}
	return parseFloat(parts[1]), parseFloat(parts[0]) // lat, lon
}

func parseFloat(s string) float64 {
	f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0
	}
	return f
}

// articleTitle extracts the page title from an en.wikipedia.org article URL.
func articleTitle(article string) (string, bool) {
	i := strings.Index(article, "/wiki/")
	if i < 0 {
		return "", false
	}
	title := article[i+len("/wiki/"):]
	if title == "" {
		return "", false
	}
	// The URI already percent-encodes the title; decode then re-encode so the
	// summary path is correct (avoids double-escaping).
	if dec, err := url.PathUnescape(title); err == nil {
		title = dec
	}
	return title, true
}

func parseBorders(res *sparqlResult) []market.CountryRef {
	var out []market.CountryRef
	for _, row := range res.Results.Bindings {
		iso2 := strings.ToUpper(row.get("iso2"))
		name := row.get("nLabel")
		if iso2 == "" || name == "" {
			continue // only keep neighbours that are real countries (have an ISO2)
		}
		out = append(out, market.CountryRef{Code: iso2, Name: name})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func parseMemberships(res *sparqlResult) []string {
	var out []string
	for _, row := range res.Results.Bindings {
		m := row.get("m")
		qid := m[strings.LastIndexByte(m, '/')+1:]
		if disp, ok := notableMemberships[qid]; ok {
			out = append(out, disp)
		}
	}
	sort.Strings(out)
	return out
}

// countryQID extracts the country's Wikidata Q-id (e.g. "Q155") from the
// scalar query's `?c` binding.
func countryQID(res *sparqlResult) string {
	if res == nil || len(res.Results.Bindings) == 0 {
		return ""
	}
	return qidFromURI(res.Results.Bindings[0].get("c"))
}

// qidFromURI trims "http://www.wikidata.org/entity/Q155" to "Q155".
func qidFromURI(uri string) string {
	if i := strings.LastIndexByte(uri, '/'); i >= 0 {
		return uri[i+1:]
	}
	return ""
}

type electionRow struct {
	name    string
	date    time.Time
	prec    int
	article string
}

func (r electionRow) election() *market.Election {
	return &market.Election{Name: r.name, Date: formatElectionDate(r.date, r.prec), URL: r.article}
}

// formatElectionDate renders a date at the precision Wikidata stored it:
// day → "2006-01-02", month → "2006-01", year → "2006".
func formatElectionDate(d time.Time, prec int) string {
	switch prec {
	case 9:
		return d.Format("2006")
	case 10:
		return d.Format("2006-01")
	default:
		return d.Format("2006-01-02")
	}
}

// parsePolitics reduces the politics-query rows (a cross-product of the
// optional legislature, parties and elections) into the profile's politics
// fields. Missing data yields empty results, never an error.
func parsePolitics(res *sparqlResult, today time.Time) (legislature string, parties []string, last, next *market.Election) {
	legs := stringSet{}
	partySet := stringSet{}
	// Dedupe elections by (label, date): the cross-product repeats each row.
	elecs := map[string]electionRow{}
	for _, row := range res.Results.Bindings {
		if l := label(row.get("legLabel")); l != "" {
			legs.add(l)
		}
		if p := row.get("partyLabel"); p != "" {
			partySet.add(p)
		}
		name := row.get("electLabel")
		dateStr := row.get("electDate")
		if name == "" || dateStr == "" {
			continue
		}
		d, err := time.Parse(time.RFC3339, dateStr)
		if err != nil {
			continue
		}
		key := name + "|" + dateStr
		if _, ok := elecs[key]; ok {
			continue
		}
		elecs[key] = electionRow{
			name:    name,
			date:    d,
			prec:    parsePrecision(row.get("electPrec")),
			article: row.get("electArticle"),
		}
	}

	legislature = strings.Join(legs.sorted(), ", ")
	parties = partySet.sorted()
	if len(parties) > 3 {
		parties = parties[:3]
	}
	last, next = selectElections(elecs, today)
	return legislature, parties, last, next
}

// selectElections picks the most recent election on or before today and the
// earliest one after today. On a date tie it prefers the entry with a
// Wikipedia article, then the lexicographically smaller name, so the choice
// is deterministic.
func selectElections(elecs map[string]electionRow, today time.Time) (last, next *market.Election) {
	rows := make([]electionRow, 0, len(elecs))
	for _, r := range elecs {
		rows = append(rows, r)
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if !a.date.Equal(b.date) {
			return a.date.Before(b.date)
		}
		if (a.article != "") != (b.article != "") {
			return a.article != ""
		}
		return a.name < b.name
	})
	for i := len(rows) - 1; i >= 0; i-- {
		if !rows[i].date.After(today) {
			e := rows[i].election()
			last = e
			break
		}
	}
	for _, r := range rows {
		if r.date.After(today) {
			e := r.election()
			next = e
			break
		}
	}
	return last, next
}

// parsePrecision parses a Wikidata timePrecision literal (11=day, 10=month,
// 9=year); unknown values default to day.
func parsePrecision(s string) int {
	if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil {
		return n
	}
	return 11
}

// label drops values the label service returned as a bare entity id
// ("Q5771800") because no label exists in any requested language.
func label(s string) string {
	if isQID(s) {
		return ""
	}
	return s
}
