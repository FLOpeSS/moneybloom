// Package sec adapts SEC EDGAR (keyless; requires a contact User-Agent) to the market capability interfaces.
package sec

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

var _ market.FilingsProvider = (*Provider)(nil)

const (
	defaultBase     = "https://www.sec.gov"
	defaultDataBase = "https://data.sec.gov"
	tickerRefresh   = 24 * time.Hour
)

// Provider implements market.FilingsProvider against SEC EDGAR.
type Provider struct {
	hc        *httpx.Client
	userAgent string
	base      string // www.sec.gov (tickers + Archives)
	dataBase  string // data.sec.gov (submissions)

	mu       sync.Mutex
	byTicker map[string]int // normalised ticker -> CIK
	loadedAt time.Time
}

func New(hc *httpx.Client, userAgent string) *Provider {
	if userAgent == "" {
		return nil // EDGAR requires an identifying UA; disabled without one
	}
	return &Provider{
		hc:        hc,
		userAgent: userAgent,
		base:      defaultBase,
		dataBase:  defaultDataBase,
		byTicker:  make(map[string]int),
	}
}

func (p *Provider) Name() string { return "sec" }

// normTicker maps a user symbol to the form SEC's company_tickers.json uses,
// which separates class shares with "-" (e.g. "BRK-B"). We normalise both
// "." and "-" so "BRK.B" and "BRK-B" resolve to the same CIK.
func normTicker(s string) string {
	return strings.ReplaceAll(strings.ToUpper(strings.TrimSpace(s)), ".", "-")
}

// cikFor resolves a ticker to its CIK, loading and caching the ticker index
// lazily (refreshed every 24h, retried on failure).
func (p *Provider) cikFor(ctx context.Context, ticker string) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.loadedAt.IsZero() || time.Since(p.loadedAt) >= tickerRefresh {
		if err := p.loadTickersLocked(ctx); err != nil {
			return 0, err
		}
	}
	cik, ok := p.byTicker[normTicker(ticker)]
	if !ok {
		return 0, market.ErrNotFound
	}
	return cik, nil
}

func (p *Provider) loadTickersLocked(ctx context.Context) error {
	var raw map[string]struct {
		CIK    int    `json:"cik_str"`
		Ticker string `json:"ticker"`
	}
	err := p.hc.GetJSON(ctx, httpx.Request{
		URL:     p.base + "/files/company_tickers.json",
		Headers: map[string]string{"User-Agent": p.userAgent},
	}, &raw)
	if err != nil {
		return fmt.Errorf("sec: load ticker index: %w", err)
	}
	m := make(map[string]int, len(raw))
	for _, v := range raw {
		if v.Ticker != "" && v.CIK > 0 {
			m[normTicker(v.Ticker)] = v.CIK
		}
	}
	if len(m) == 0 {
		return fmt.Errorf("sec: empty ticker index")
	}
	p.byTicker = m
	p.loadedAt = time.Now()
	return nil
}

type submissions struct {
	Filings struct {
		Recent struct {
			Form        []string `json:"form"`
			FilingDate  []string `json:"filingDate"`
			ReportDate  []string `json:"reportDate"`
			Accession   []string `json:"accessionNumber"`
			PrimaryDoc  []string `json:"primaryDocument"`
			PrimaryDesc []string `json:"primaryDocDescription"`
		} `json:"recent"`
	} `json:"filings"`
}

func (p *Provider) Filings(ctx context.Context, symbol string, limit int) ([]market.Filing, error) {
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	cik, err := p.cikFor(ctx, symbol)
	if err != nil {
		return nil, err
	}
	var sub submissions
	if err := p.hc.GetJSON(ctx, httpx.Request{
		URL:     p.dataBase + "/submissions/CIK" + fmt.Sprintf("%010d", cik) + ".json",
		Headers: map[string]string{"User-Agent": p.userAgent},
	}, &sub); err != nil {
		return nil, err
	}

	r := sub.Filings.Recent
	n := len(r.Form)
	if limit > 0 && limit < n {
		n = limit
	}
	out := make([]market.Filing, 0, n)
	for i := 0; i < n; i++ {
		accession := at(r.Accession, i)
		if accession == "" || at(r.FilingDate, i) == "" {
			continue
		}
		primaryDoc := at(r.PrimaryDoc, i)
		f := market.Filing{
			Form:        at(r.Form, i),
			ReportDate:  at(r.ReportDate, i),
			Description: at(r.PrimaryDesc, i),
			Accession:   accession,
		}
		if t, e := time.Parse("2006-01-02", at(r.FilingDate, i)); e == nil {
			f.Filed = t.UTC()
		}
		if primaryDoc != "" {
			f.URL = filingURL(p.base, cik, accession, primaryDoc)
		}
		out = append(out, f)
	}
	if len(out) == 0 {
		return nil, market.ErrNotFound
	}
	return out, nil
}

func at(a []string, i int) string {
	if i >= 0 && i < len(a) {
		return a[i]
	}
	return ""
}

// filingURL builds the Archive link to the primary document:
// https://www.sec.gov/Archives/edgar/data/{cik}/{accession-no-dashes}/{doc}
func filingURL(base string, cik int, accession, primaryDoc string) string {
	cikStr := strconv.Itoa(cik) // without leading zeros
	acc := strings.ReplaceAll(accession, "-", "")
	return fmt.Sprintf("%s/Archives/edgar/data/%s/%s/%s", base, cikStr, acc, primaryDoc)
}
