//go:build live

package nasdaq

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

func TestLive(t *testing.T) {
	ctx := context.Background()
	p := New(httpx.New())

	t.Run("Quotes", func(t *testing.T) {
		qs, err := p.Quotes(ctx, []string{"AAPL", "SPY", "COMP", "BTC-USD"})
		if err != nil {
			t.Fatalf("quotes: %v", err)
		}
		for _, q := range qs {
			fmt.Printf("QUOTE %s class=%s price=%.2f chg=%.2f%% vol=%.0f state=%s time=%s\n",
				q.Symbol, q.Class, q.Price, q.ChangePct, q.Volume, q.MarketState, q.Time.Format(time.RFC3339))
		}
		fmt.Printf("COUNT quotes=%d\n", len(qs))
	})

	t.Run("ChartIntradayAAPL", func(t *testing.T) {
		c, err := p.Chart(ctx, "AAPL", market.Range1D)
		if err != nil {
			t.Fatalf("chart aapl 1d: %v", err)
		}
		fmt.Printf("CHART aapl 1d candles=%d prevClose=%.2f interval=%s first=%d last=%d\n",
			len(c.Candles), c.PrevClose, c.Interval, c.Candles[0].Time, c.Candles[len(c.Candles)-1].Time)
	})

	t.Run("ChartIntradayCOMP", func(t *testing.T) {
		c, err := p.Chart(ctx, "COMP", market.Range1D)
		if err != nil {
			t.Fatalf("chart comp 1d: %v", err)
		}
		fmt.Printf("CHART comp 1d candles=%d prevClose=%.2f\n", len(c.Candles), c.PrevClose)
	})

	t.Run("ChartDailyAAPL", func(t *testing.T) {
		c, err := p.Chart(ctx, "AAPL", market.Range1M)
		if err != nil {
			t.Fatalf("chart aapl 1m: %v", err)
		}
		first, last := c.Candles[0], c.Candles[len(c.Candles)-1]
		fmt.Printf("CHART aapl 1m candles=%d first(o=%.2f h=%.2f l=%.2f c=%.2f) last(c=%.2f)\n",
			len(c.Candles), first.Open, first.High, first.Low, first.Close, last.Close)
	})

	t.Run("ChartDailyCOMP", func(t *testing.T) {
		c, err := p.Chart(ctx, "COMP", market.Range1M)
		if err != nil {
			t.Fatalf("chart comp 1m: %v", err)
		}
		first, last := c.Candles[0], c.Candles[len(c.Candles)-1]
		fmt.Printf("CHART comp 1m candles=%d first(o=%.2f h=%.2f l=%.2f c=%.2f) last(c=%.2f)\n",
			len(c.Candles), first.Open, first.High, first.Low, first.Close, last.Close)
	})

	t.Run("ChartWeeklyAAPL", func(t *testing.T) {
		c, err := p.Chart(ctx, "AAPL", market.Range5Y)
		if err != nil {
			t.Fatalf("chart aapl 5y: %v", err)
		}
		fmt.Printf("CHART aapl 5y weekly=%d interval=%s\n", len(c.Candles), c.Interval)
	})

	t.Run("Search", func(t *testing.T) {
		rs, err := p.Search(ctx, "apple", 10)
		if err != nil {
			t.Fatalf("search: %v", err)
		}
		for _, r := range rs {
			fmt.Printf("SEARCH %s class=%s %s (%s)\n", r.Symbol, r.Class, r.Name, r.Exchange)
		}
		fmt.Printf("COUNT search=%d\n", len(rs))
	})

	t.Run("News", func(t *testing.T) {
		items, err := p.News(ctx, "aapl", 10)
		if err != nil {
			t.Fatalf("news aapl: %v", err)
		}
		for _, n := range items[:min(3, len(items))] {
			fmt.Printf("NEWS id=%s pub=%s syms=%v %s %s\n", n.ID, n.Publisher, n.Symbols, n.Title, n.URL)
		}
		fmt.Printf("COUNT news=%d\n", len(items))
	})

	t.Run("Profile", func(t *testing.T) {
		pr, err := p.Profile(ctx, "AAPL")
		if err != nil {
			t.Fatalf("profile: %v", err)
		}
		fmt.Printf("PROFILE name=%q sector=%q industry=%q stats=%d\n",
			pr.Name, pr.Sector, pr.Industry, len(pr.KeyStats))
	})

	t.Run("Financials", func(t *testing.T) {
		f, err := p.Financials(ctx, "AAPL", true)
		if err != nil {
			t.Fatalf("financials annual: %v", err)
		}
		for _, s := range f.Statements {
			fmt.Printf("FIN %s/%s periods=%d rows=%d\n", f.Frequency, s.Kind, len(s.Periods), len(s.Rows))
			if s.Kind == "income" && len(s.Rows) > 0 {
				fmt.Printf("  row0 %q vals=%v\n", s.Rows[0].Label, deref(s.Rows[0].Values))
			}
		}
	})

	t.Run("Movers", func(t *testing.T) {
		m, err := p.Movers(ctx)
		if err != nil {
			t.Fatalf("movers: %v", err)
		}
		fmt.Printf("MOVERS gainers=%d losers=%d active=%d asOf=%q\n",
			len(m.Gainers), len(m.Losers), len(m.MostActive), m.AsOf)
	})

	t.Run("Earnings", func(t *testing.T) {
		date := time.Now().UTC().Format("2006-01-02")
		evs, err := p.Earnings(ctx, date)
		if err != nil {
			t.Fatalf("earnings: %v", err)
		}
		fmt.Printf("COUNT earnings(%s)=%d\n", date, len(evs))
	})

	t.Run("MarketStatus", func(t *testing.T) {
		ms, err := p.MarketStatus(ctx)
		if err != nil {
			t.Fatalf("marketstatus: %v", err)
		}
		fmt.Printf("STATUS state=%s label=%q countdown=%q\n", ms.State, ms.Label, ms.Countdown)
	})

	t.Run("NotFound", func(t *testing.T) {
		_, err := p.Chart(ctx, "ZZZZZZZ", market.Range1M)
		if !errors.Is(err, market.ErrNotFound) {
			t.Fatalf("expected ErrNotFound, got %v", err)
		}
		fmt.Println("NOTFOUND ok (ErrNotFound)")
	})
}

func deref(vs []*float64) []float64 {
	out := make([]float64, len(vs))
	for i, v := range vs {
		if v != nil {
			out[i] = *v
		}
	}
	return out
}
