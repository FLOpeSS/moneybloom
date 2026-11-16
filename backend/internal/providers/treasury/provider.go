// Package treasury adapts the US Treasury daily par yield curve CSV (keyless)
// to the market capability interfaces.
package treasury

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

const defaultBase = "https://home.treasury.gov/resource-center/data-chart-center/interest-rates/daily-treasury-rates.csv"

// Provider implements market.YieldCurveProvider.
type Provider struct {
	hc   *httpx.Client
	base string
}

func New(hc *httpx.Client) *Provider {
	return &Provider{hc: hc, base: defaultBase}
}

func (p *Provider) Name() string { return "treasury" }

var _ market.YieldCurveProvider = (*Provider)(nil)

// tenorOrder maps CSV column headers to tenors and x-axis month counts, in
// short→long order. The "1.5 Month" column is skipped: months must be an
// integer and 1.5M is redundant between 1M and 2M.
var tenorOrder = []struct {
	column string
	tenor  string
	months int
}{
	{"1 Mo", "1M", 1},
	{"2 Mo", "2M", 2},
	{"3 Mo", "3M", 3},
	{"4 Mo", "4M", 4},
	{"6 Mo", "6M", 6},
	{"1 Yr", "1Y", 12},
	{"2 Yr", "2Y", 24},
	{"3 Yr", "3Y", 36},
	{"5 Yr", "5Y", 60},
	{"7 Yr", "7Y", 84},
	{"10 Yr", "10Y", 120},
	{"20 Yr", "20Y", 240},
	{"30 Yr", "30Y", 360},
}

// YieldCurve returns the most recent US Treasury par yield curve. In early
// January the current-year file may be empty, so an empty curve falls back to
// the previous year's file.
func (p *Provider) YieldCurve(ctx context.Context) (*market.YieldCurve, error) {
	year := time.Now().Year()
	c, err := p.load(ctx, year)
	if err != nil {
		return nil, err
	}
	if len(c.Points) == 0 {
		c2, err := p.load(ctx, year-1)
		if err != nil {
			return nil, err
		}
		c = c2
	}
	return c, nil
}

func (p *Provider) load(ctx context.Context, year int) (*market.YieldCurve, error) {
	u := fmt.Sprintf("%s/%d/all?type=daily_treasury_yield_curve&field_tdr_date_value=%d&page&_format=csv",
		p.base, year, year)
	body, err := p.hc.Get(ctx, httpx.Request{URL: u})
	if err != nil {
		if errors.Is(err, market.ErrNotFound) {
			// No file yet for this year.
			return &market.YieldCurve{Source: p.Name()}, nil
		}
		return nil, err
	}
	return parseCurve(body, p.Name())
}

// parseCurve reads the first data row (the most recent) of a Treasury yield
// curve CSV. Empty cells are skipped.
func parseCurve(body []byte, source string) (*market.YieldCurve, error) {
	r := csv.NewReader(strings.NewReader(string(body)))
	header, err := r.Read()
	if err != nil {
		if err == io.EOF {
			return &market.YieldCurve{Source: source}, nil
		}
		return nil, err
	}
	col := make(map[string]int, len(header))
	for i, h := range header {
		col[strings.TrimSpace(h)] = i
	}
	var first []string
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		first = rec
		break
	}
	if len(first) == 0 {
		return &market.YieldCurve{Source: source}, nil
	}

	dateIdx, ok := col["Date"]
	if !ok || dateIdx >= len(first) {
		return nil, fmt.Errorf("treasury CSV missing Date column")
	}
	curve := &market.YieldCurve{Date: isoDate(first[dateIdx]), Source: source}
	for _, t := range tenorOrder {
		idx, ok := col[t.column]
		if !ok || idx >= len(first) {
			continue
		}
		raw := strings.TrimSpace(first[idx])
		if raw == "" {
			continue // skip empty cell
		}
		y, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			continue
		}
		curve.Points = append(curve.Points, market.CurvePoint{Tenor: t.tenor, Months: t.months, Yield: y})
	}
	return curve, nil
}

// isoDate normalises the CSV's MM/DD/YYYY dates to YYYY-MM-DD.
func isoDate(mdy string) string {
	t, err := time.Parse("1/2/2006", strings.TrimSpace(mdy))
	if err != nil {
		return strings.TrimSpace(mdy)
	}
	return t.Format("2006-01-02")
}
