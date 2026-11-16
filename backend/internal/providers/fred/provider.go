// Package fred adapts FRED (keyless CSV, or JSON API when a key is set) to the
// market capability interfaces.
package fred

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

const (
	defaultCSVBase = "https://fred.stlouisfed.org/graph/fredgraph.csv"
	defaultAPIBase = "https://api.stlouisfed.org/fred/series/observations"
)

// Provider implements market.MacroProvider.
type Provider struct {
	hc      *httpx.Client
	apiKey  string
	csvBase string
	apiBase string
}

func New(hc *httpx.Client, apiKey string) *Provider {
	return &Provider{hc: hc, apiKey: apiKey, csvBase: defaultCSVBase, apiBase: defaultAPIBase}
}

func (p *Provider) Name() string { return "fred" }

var _ market.MacroProvider = (*Provider)(nil)

type seriesMeta struct {
	Title string
	Units string
}

// known holds display metadata for well-known series; others fall back to the
// series id as the title.
var known = map[string]seriesMeta{
	"DGS10":        {"10-Year Treasury Yield", "%"},
	"DGS2":         {"2-Year Treasury Yield", "%"},
	"DGS3MO":       {"3-Month Treasury Yield", "%"},
	"T10Y2Y":       {"10Y–2Y Spread", "%"},
	"FEDFUNDS":     {"Fed Funds Rate", "%"},
	"CPIAUCSL":     {"CPI (All Urban)", "index"},
	"UNRATE":       {"Unemployment Rate", "%"},
	"GDP":          {"Nominal GDP", "bn USD"},
	"M2SL":         {"M2 Money Supply", "bn USD"},
	"VIXCLS":       {"VIX", "index"},
	"DCOILWTICO":   {"WTI Crude", "USD/bbl"},
	"DEXUSEU":      {"USD per EUR", ""},
	"MORTGAGE30US": {"30Y Mortgage Rate", "%"},
	"ICSA":         {"Initial Jobless Claims", "thousands"},
	"PAYEMS":       {"Nonfarm Payrolls", "thousands"},
	"BAMLH0A0HYM2": {"High-Yield Spread", "%"},
	"SP500":        {"S&P 500", "index"},
}

// KnownSeries returns the well-known series (metadata only, no points) so the
// UI can offer a picker.
func KnownSeries() []market.MacroSeries {
	ids := make([]string, 0, len(known))
	for id := range known {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]market.MacroSeries, 0, len(ids))
	for _, id := range ids {
		m := known[id]
		out = append(out, market.MacroSeries{ID: id, Title: m.Title, Units: m.Units})
	}
	return out
}

// Series returns observations for a series id from `from` onwards.
func (p *Provider) Series(ctx context.Context, id string, from time.Time) (*market.MacroSeries, error) {
	id = strings.ToUpper(strings.TrimSpace(id))
	if id == "" {
		return nil, market.ErrNotFound
	}
	var (
		points []market.MacroPoint
		err    error
	)
	if p.apiKey == "" {
		points, err = p.fetchCSV(ctx, id, from)
	} else {
		points, err = p.fetchJSON(ctx, id, from)
	}
	if err != nil {
		return nil, err
	}
	meta, ok := known[id]
	title := id
	if ok {
		title = meta.Title
	}
	return &market.MacroSeries{
		ID:     id,
		Title:  title,
		Units:  meta.Units,
		Points: points,
		Source: p.Name(),
	}, nil
}

// fetchCSV uses the keyless fredgraph CSV. Missing values ("" or ".") are
// skipped. An HTML body means the series id is unknown.
func (p *Provider) fetchCSV(ctx context.Context, id string, from time.Time) ([]market.MacroPoint, error) {
	u := fmt.Sprintf("%s?id=%s&cosd=%s", p.csvBase, url.QueryEscape(id), from.Format("2006-01-02"))
	body, err := p.hc.Get(ctx, httpx.Request{URL: u})
	if err != nil {
		return nil, err
	}
	if looksLikeHTML(body) {
		return nil, market.ErrNotFound
	}
	r := csv.NewReader(strings.NewReader(string(body)))
	records, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	points := make([]market.MacroPoint, 0, len(records))
	for i, rec := range records {
		if i == 0 {
			continue // header: observation_date,{ID}
		}
		if len(rec) < 2 {
			continue
		}
		val := strings.TrimSpace(rec[1])
		if val == "" || val == "." {
			continue
		}
		f, err := strconv.ParseFloat(val, 64)
		if err != nil {
			continue
		}
		points = append(points, market.MacroPoint{Date: strings.TrimSpace(rec[0]), Value: f})
	}
	return points, nil
}

// fetchJSON uses the FRED observations API (requires a key). FRED reports an
// unknown series with an error body rather than 404, so map that to NotFound.
func (p *Provider) fetchJSON(ctx context.Context, id string, from time.Time) ([]market.MacroPoint, error) {
	u := fmt.Sprintf("%s?series_id=%s&observation_start=%s&api_key=%s&file_type=json",
		p.apiBase, url.QueryEscape(id), from.Format("2006-01-02"), url.QueryEscape(p.apiKey))
	body, err := p.hc.Get(ctx, httpx.Request{URL: u})
	if err != nil {
		if strings.Contains(err.Error(), "does not exist") {
			return nil, market.ErrNotFound
		}
		return nil, err
	}
	if fredError(body) != "" {
		return nil, market.ErrNotFound
	}
	var obs obsResponse
	if err := json.Unmarshal(body, &obs); err != nil {
		return nil, fmt.Errorf("decode fred observations: %w", err)
	}
	points := make([]market.MacroPoint, 0, len(obs.Observations))
	for _, o := range obs.Observations {
		v := strings.TrimSpace(o.Value)
		if v == "" || v == "." {
			continue
		}
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			continue
		}
		points = append(points, market.MacroPoint{Date: o.Date, Value: f})
	}
	return points, nil
}

func looksLikeHTML(b []byte) bool {
	s := strings.TrimSpace(string(b))
	return strings.HasPrefix(s, "<")
}

// fredError returns the error message when body is a FRED error payload.
func fredError(b []byte) string {
	var e struct {
		ErrorCode int    `json:"error_code"`
		Message   string `json:"error_message"`
	}
	if err := json.Unmarshal(b, &e); err == nil && e.ErrorCode != 0 {
		return e.Message
	}
	return ""
}

type obsResponse struct {
	Observations []observation `json:"observations"`
}

type observation struct {
	Date  string `json:"date"`
	Value string `json:"value"`
}
