package nasdaq

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"sync"

	"moneybloom/internal/market"
)

type profileField struct {
	Label string          `json:"label"`
	Value json.RawMessage `json:"value"`
}

type summaryData struct {
	Symbol      string          `json:"symbol"`
	SummaryData json.RawMessage `json:"summaryData"`
	AssetClass  string          `json:"assetClass"`
}

func (p *Provider) Profile(ctx context.Context, symbol string) (*market.Profile, error) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	if sym == "" {
		return nil, market.ErrNotFound
	}
	if _, _, ok := market.ParseFXPair(sym); ok {
		return nil, market.ErrUnsupported
	}
	class := p.class(sym)

	type profileResult struct {
		fields map[string]profileField
		err    error
	}
	type summaryResult struct {
		data summaryData
		err  error
	}

	var (
		prof profileResult
		sum  summaryResult
		wg   sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		var fields map[string]profileField
		err := p.getData(ctx, p.apiURL("/api/company/"+sym+"/company-profile"), &fields)
		prof = profileResult{fields: fields, err: err}
	}()
	go func() {
		defer wg.Done()
		var data summaryData
		u := p.apiURL("/api/quote/"+sym+"/summary?") + "assetclass=" + url.QueryEscape(class)
		err := p.getData(ctx, u, &data)
		sum = summaryResult{data: data, err: err}
	}()
	wg.Wait()

	// The summary is authoritative: without it we have nothing.
	if sum.err != nil {
		return nil, sum.err
	}

	profile := &market.Profile{Symbol: sym, Source: p.Name()}
	if prof.err == nil && prof.fields != nil {
		profile.Name = fieldValue(prof.fields, "CompanyName")
		profile.Description = fieldValue(prof.fields, "CompanyDescription")
		profile.Sector = fieldValue(prof.fields, "Sector")
		profile.Industry = fieldValue(prof.fields, "Industry")
		profile.Website = fieldValue(prof.fields, "CompanyUrl")
		profile.Country = fieldValue(prof.fields, "Region")
	}
	if profile.Name == "" && sum.data.Symbol != "" {
		profile.Name = sum.data.Symbol
	}

	stats, err := parseKeyValues(sum.data.SummaryData)
	if err == nil {
		profile.KeyStats = tidyStats(stats)
	}
	return profile, nil
}

func fieldValue(fields map[string]profileField, key string) string {
	if f, ok := fields[key]; ok {
		return rawToDisplay(f.Value)
	}
	return ""
}
