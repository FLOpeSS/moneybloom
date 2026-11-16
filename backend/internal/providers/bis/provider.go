// Package bis adapts BIS central-bank policy-rate statistics (keyless SDMX CSV)
// to market.PolicyRateProvider.
package bis

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

const defaultBase = "https://stats.bis.org/api/v2/data/dataflow/BIS/WS_CBPOL/1.0/M"

// Provider implements market.PolicyRateProvider.
type Provider struct {
	hc   *httpx.Client
	base string
}

func New(hc *httpx.Client) *Provider { return &Provider{hc: hc, base: defaultBase} }

func (p *Provider) Name() string { return "bis" }

var _ market.PolicyRateProvider = (*Provider)(nil)

// obs is one CSV data row reduced to the columns we need.
type obs struct {
	area  string
	time  string
	value float64
}

// PolicyRate returns the monthly policy-rate history for an ISO2 code
// ("XM" = euro area). Unknown codes return ErrNotFound (upstream 404).
func (p *Provider) PolicyRate(ctx context.Context, code string) (*market.Indicator, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	u := fmt.Sprintf("%s.%s?format=csv&startPeriod=1990-01", p.base, code)
	body, err := p.hc.Get(ctx, httpx.Request{URL: u})
	if err != nil {
		return nil, err
	}
	rows, err := parseCSV(body)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, market.ErrNotFound
	}
	meta, _ := market.IndicatorByID(market.IndPolicyRate)
	pts := make([]market.MacroPoint, 0, len(rows))
	for _, o := range rows {
		pts = append(pts, market.MacroPoint{Date: o.time, Value: o.value})
	}
	sort.Slice(pts, func(i, j int) bool { return pts[i].Date < pts[j].Date })
	return &market.Indicator{IndicatorMeta: meta, Points: pts, Source: p.Name()}, nil
}

// PolicyRates returns the latest policy rate for every covered economy,
// keyed by REF_AREA (ISO2, "XM" for the euro area).
func (p *Provider) PolicyRates(ctx context.Context) (map[string]market.LatestValue, error) {
	u := fmt.Sprintf("%s.?format=csv&lastNObservations=1", p.base)
	body, err := p.hc.Get(ctx, httpx.Request{URL: u})
	if err != nil {
		return nil, err
	}
	rows, err := parseCSV(body)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, market.ErrNotFound
	}
	out := make(map[string]market.LatestValue, len(rows))
	for _, o := range rows {
		out[o.area] = market.LatestValue{Value: o.value, Date: o.time}
	}
	return out, nil
}

// parseCSV decodes the BIS SDMX CSV, looking columns up by header name (never
// by index) and skipping rows whose OBS_VALUE is empty or not a number.
func parseCSV(body []byte) ([]obs, error) {
	r := csv.NewReader(strings.NewReader(string(body)))
	header, err := r.Read()
	if err != nil {
		if err == io.EOF {
			return nil, nil
		}
		return nil, err
	}
	col := make(map[string]int, len(header))
	for i, h := range header {
		col[strings.TrimSpace(h)] = i
	}
	areaIdx, ok := col["REF_AREA"]
	if !ok {
		return nil, fmt.Errorf("bis CSV missing REF_AREA column")
	}
	timeIdx, ok := col["TIME_PERIOD"]
	if !ok {
		return nil, fmt.Errorf("bis CSV missing TIME_PERIOD column")
	}
	valIdx, ok := col["OBS_VALUE"]
	if !ok {
		return nil, fmt.Errorf("bis CSV missing OBS_VALUE column")
	}

	var rows []obs
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if areaIdx >= len(rec) || timeIdx >= len(rec) || valIdx >= len(rec) {
			continue
		}
		raw := strings.TrimSpace(rec[valIdx])
		if raw == "" {
			continue
		}
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			continue // drops "", "NaN", "Inf"
		}
		rows = append(rows, obs{
			area:  strings.TrimSpace(rec[areaIdx]),
			time:  strings.TrimSpace(rec[timeIdx]),
			value: v,
		})
	}
	return rows, nil
}
