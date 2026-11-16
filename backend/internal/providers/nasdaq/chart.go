package nasdaq

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

// intradayPoint is one row of the charttype=rs (real-time) response.
type intradayPoint struct {
	X int64   `json:"x"` // unix milliseconds
	Y float64 `json:"y"`
	W float64 `json:"w"` // shares
	Z struct {
		Time    string `json:"time"`
		Shares  string `json:"shares"`
		Price   string `json:"price"`
		PrevCls string `json:"prevCls"`
	} `json:"z"`
}

// dailyPoint is one row of the daily chart response.
type dailyPoint struct {
	X int64   `json:"x"`
	Y float64 `json:"y"`
	Z struct {
		High     string `json:"high"`
		Low      string `json:"low"`
		Open     string `json:"open"`
		Close    string `json:"close"`
		Volume   string `json:"volume"`
		DateTime string `json:"dateTime"`
		Value    string `json:"value"`
	} `json:"z"`
}

// historicalRow is one row of the historical trades table.
type historicalRow struct {
	Date   string `json:"date"` // "MM/DD/YYYY"
	Close  string `json:"close"`
	Volume string `json:"volume"`
	Open   string `json:"open"`
	High   string `json:"high"`
	Low    string `json:"low"`
}

func (p *Provider) Chart(ctx context.Context, symbol string, r market.Range) (*market.Chart, error) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	if sym == "" {
		return nil, market.ErrNotFound
	}
	if _, _, ok := market.ParseFXPair(sym); ok {
		return nil, market.ErrUnsupported
	}
	class := p.class(sym)

	switch r {
	case market.Range1D:
		return p.chartIntraday(ctx, sym, class)
	case market.Range5Y, market.RangeMax:
		return p.chartWeekly(ctx, sym, class, r)
	default:
		return p.chartDaily(ctx, sym, class, r)
	}
}

func (p *Provider) chartIntraday(ctx context.Context, sym, class string) (*market.Chart, error) {
	u := p.apiURL("/api/quote/"+sym+"/chart?") + "assetclass=" + url.QueryEscape(class) + "&charttype=rs"
	var data struct {
		Chart         []intradayPoint `json:"chart"`
		PreviousClose string          `json:"previousClose"`
	}
	if err := p.getData(ctx, u, &data); err != nil {
		return nil, err
	}
	candles := make([]market.Candle, 0, len(data.Chart))
	prevClose := httpx.NumOr0(data.PreviousClose)
	for _, pt := range data.Chart {
		if prevClose == 0 && pt.Z.PrevCls != "" {
			prevClose = httpx.NumOr0(pt.Z.PrevCls)
		}
		if pt.Y == 0 && pt.X == 0 {
			continue
		}
		vol := pt.W
		if vol == 0 {
			vol = httpx.NumOr0(pt.Z.Shares)
		}
		candles = append(candles, market.Candle{
			Time:   pt.X / 1000,
			Open:   pt.Y,
			High:   pt.Y,
			Low:    pt.Y,
			Close:  pt.Y,
			Volume: vol,
		})
	}
	if len(candles) == 0 {
		return nil, market.ErrNotFound
	}
	return &market.Chart{
		Symbol:    sym,
		Range:     market.Range1D,
		Interval:  "1m",
		PrevClose: prevClose,
		Candles:   candles,
		Source:    p.Name(),
	}, nil
}

func (p *Provider) chartDaily(ctx context.Context, sym, class string, r market.Range) (*market.Chart, error) {
	from, to := rangeWindow(r)
	candles, prevClose, err := p.daily(ctx, sym, class, from, to)
	if err != nil {
		return nil, err
	}
	// Indices return close-only rows from the chart endpoint; the historical
	// table carries full OHLC.
	if len(candles) == 0 || closeOnly(candles) {
		if hc, err := p.historicalDaily(ctx, sym, class, from, to); err == nil && len(hc) > 0 {
			candles = hc
		}
	}
	if len(candles) == 0 {
		return nil, market.ErrNotFound
	}
	return &market.Chart{
		Symbol:    sym,
		Range:     r,
		Interval:  "1d",
		PrevClose: prevClose,
		Candles:   candles,
		Source:    p.Name(),
	}, nil
}

func (p *Provider) chartWeekly(ctx context.Context, sym, class string, r market.Range) (*market.Chart, error) {
	from, to := rangeWindow(r)
	candles, prevClose, err := p.daily(ctx, sym, class, from, to)
	if err != nil {
		return nil, err
	}
	// If the chart endpoint was limited (or returned index close-only rows),
	// fall back to the historical table.
	if len(candles) == 0 || closeOnly(candles) {
		candles, err = p.historicalDaily(ctx, sym, class, from, to)
		if err != nil {
			return nil, err
		}
	}
	weekly := aggregateWeekly(candles)
	if len(weekly) == 0 {
		return nil, market.ErrNotFound
	}
	return &market.Chart{
		Symbol:    sym,
		Range:     r,
		Interval:  "1wk",
		PrevClose: prevClose,
		Candles:   weekly,
		Source:    p.Name(),
	}, nil
}

// daily fetches daily candles from the chart endpoint for [from, to].
func (p *Provider) daily(ctx context.Context, sym, class, from, to string) ([]market.Candle, float64, error) {
	q := url.Values{}
	q.Set("assetclass", class)
	q.Set("fromdate", from)
	q.Set("todate", to)
	u := p.apiURL("/api/quote/"+sym+"/chart?") + q.Encode()

	var data struct {
		Chart         []dailyPoint `json:"chart"`
		PreviousClose string       `json:"previousClose"`
	}
	if err := p.getData(ctx, u, &data); err != nil {
		return nil, 0, err
	}
	candles := make([]market.Candle, 0, len(data.Chart))
	for _, pt := range data.Chart {
		open := httpx.NumOr0(pt.Z.Open)
		high := httpx.NumOr0(pt.Z.High)
		low := httpx.NumOr0(pt.Z.Low)
		close := httpx.NumOr0(pt.Z.Close)
		if close == 0 {
			close = pt.Y
		}
		if close == 0 && open == 0 && high == 0 && low == 0 {
			continue
		}
		candles = append(candles, market.Candle{
			Time:   pt.X / 1000,
			Open:   open,
			High:   high,
			Low:    low,
			Close:  close,
			Volume: httpx.NumOr0(pt.Z.Volume),
		})
	}
	return candles, httpx.NumOr0(data.PreviousClose), nil
}

// historicalDaily fetches daily candles from the historical endpoint (descending)
// and returns them ascending.
func (p *Provider) historicalDaily(ctx context.Context, sym, class, from, to string) ([]market.Candle, error) {
	q := url.Values{}
	q.Set("assetclass", class)
	q.Set("fromdate", from)
	q.Set("todate", to)
	q.Set("limit", "9999")
	u := p.apiURL("/api/quote/"+sym+"/historical?") + q.Encode()

	var data struct {
		TradesTable struct {
			Rows []historicalRow `json:"rows"`
		} `json:"tradesTable"`
	}
	if err := p.getData(ctx, u, &data); err != nil {
		return nil, err
	}
	rows := data.TradesTable.Rows
	candles := make([]market.Candle, 0, len(rows))
	for i := len(rows) - 1; i >= 0; i-- {
		row := rows[i]
		t, err := time.Parse("01/02/2006", row.Date)
		if err != nil {
			continue
		}
		candles = append(candles, market.Candle{
			Time:   t.Unix(),
			Open:   httpx.NumOr0(row.Open),
			High:   httpx.NumOr0(row.High),
			Low:    httpx.NumOr0(row.Low),
			Close:  httpx.NumOr0(row.Close),
			Volume: httpx.NumOr0(row.Volume),
		})
	}
	return candles, nil
}

// rangeWindow returns the from/to YYYY-MM-DD for a range.
func rangeWindow(r market.Range) (string, string) {
	now := time.Now().UTC()
	to := now.Format("2006-01-02")
	switch r {
	case market.Range5D:
		return now.AddDate(0, 0, -5).Format("2006-01-02"), to
	case market.Range1M:
		return now.AddDate(0, -1, 0).Format("2006-01-02"), to
	case market.Range6M:
		return now.AddDate(0, -6, 0).Format("2006-01-02"), to
	case market.RangeYTD:
		return fmt.Sprintf("%04d-01-01", now.Year()), to
	case market.Range1Y:
		return now.AddDate(-1, 0, 0).Format("2006-01-02"), to
	case market.Range5Y:
		return now.AddDate(-5, 0, 0).Format("2006-01-02"), to
	case market.RangeMax:
		return "1900-01-01", to
	}
	return now.AddDate(0, 0, -1).Format("2006-01-02"), to
}

// closeOnly reports whether every candle lacks OHLC values (only Close set),
// which the index chart endpoint returns.
func closeOnly(candles []market.Candle) bool {
	if len(candles) == 0 {
		return false
	}
	for _, c := range candles {
		if c.Open != 0 || c.High != 0 || c.Low != 0 {
			return false
		}
	}
	return true
}

// aggregateWeekly folds daily candles into weekly OHLCV bars keyed to each
// candle's Monday. Input is expected ascending.
func aggregateWeekly(daily []market.Candle) []market.Candle {
	var out []market.Candle
	var cur *market.Candle
	var curKey string
	for _, c := range daily {
		t := time.Unix(c.Time, 0).UTC()
		wd := (int(t.Weekday()) + 6) % 7 // Monday == 0
		monday := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -wd)
		key := monday.Format("2006-01-02")
		if cur == nil || key != curKey {
			if cur != nil {
				out = append(out, *cur)
			}
			nc := c
			cur = &nc
			curKey = key
			continue
		}
		if c.High > cur.High {
			cur.High = c.High
		}
		if c.Low < cur.Low {
			cur.Low = c.Low
		}
		cur.Close = c.Close
		cur.Volume += c.Volume
	}
	if cur != nil {
		out = append(out, *cur)
	}
	return out
}
