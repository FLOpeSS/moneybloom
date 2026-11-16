package nasdaq

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

// table is one statement: headers (value1=label column, value2..=periods) and
// rows (value1=label, value2..=values). Values are display strings.
type table struct {
	Headers map[string]string            `json:"headers"`
	Rows    []map[string]json.RawMessage `json:"rows"`
}

type financialsData struct {
	Symbol               string            `json:"symbol"`
	Tabs                 map[string]string `json:"tabs"`
	IncomeStatementTable table             `json:"incomeStatementTable"`
	BalanceSheetTable    table             `json:"balanceSheetTable"`
	CashFlowTable        table             `json:"cashFlowTable"`
	FinancialRatiosTable table             `json:"financialRatiosTable"`
}

func (p *Provider) Financials(ctx context.Context, symbol string, annual bool) (*market.Financials, error) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	if sym == "" {
		return nil, market.ErrNotFound
	}
	if _, _, ok := market.ParseFXPair(sym); ok {
		return nil, market.ErrUnsupported
	}
	freq := "2"
	if annual {
		freq = "1"
	}
	u := p.apiURL("/api/company/" + sym + "/financials?frequency=" + freq)

	var data financialsData
	if err := p.getData(ctx, u, &data); err != nil {
		return nil, err
	}

	title := func(key, fallback string) string {
		if data.Tabs != nil {
			if t, ok := data.Tabs[key]; ok {
				return t
			}
		}
		return fallback
	}

	statements := []market.Statement{
		data.IncomeStatementTable.statement("income", title("incomeStatementTable", "Income Statement"), true),
		data.BalanceSheetTable.statement("balance", title("balanceSheetTable", "Balance Sheet"), true),
		data.CashFlowTable.statement("cashflow", title("cashFlowTable", "Cash Flow"), true),
		data.FinancialRatiosTable.statement("ratios", title("financialRatiosTable", "Financial Ratios"), false),
	}

	frequency := "quarterly"
	if annual {
		frequency = "annual"
	}
	return &market.Financials{
		Symbol:     sym,
		Frequency:  frequency,
		Statements: statements,
		Source:     p.Name(),
	}, nil
}

// statement converts a table into a market.Statement. Values are in thousands
// for monetary statements (thousands=true) and percent numbers for ratios.
func (t *table) statement(kind, title string, thousands bool) market.Statement {
	n := len(t.Headers)
	var periods []string
	for i := 2; i <= n; i++ {
		if h, ok := t.Headers["value"+strconv.Itoa(i)]; ok {
			periods = append(periods, h)
		}
	}

	var rows []market.StmtRow
	for _, r := range t.Rows {
		label := rawToDisplay(r["value1"])
		vals := make([]*float64, 0, len(periods))
		hasData := false
		for i := 2; i <= n; i++ {
			raw, ok := r["value"+strconv.Itoa(i)]
			if !ok {
				vals = append(vals, nil)
				continue
			}
			f, ok2 := httpx.Num(rawToDisplay(raw))
			if !ok2 {
				vals = append(vals, nil)
				continue
			}
			if thousands {
				f *= 1000
			}
			vals = append(vals, &f)
			hasData = true
		}
		if !hasData {
			// section header row (e.g. "Current Assets") with no figures.
			continue
		}
		rows = append(rows, market.StmtRow{Label: label, Values: vals})
	}

	return market.Statement{
		Kind:    kind,
		Title:   title,
		Periods: periods,
		Rows:    rows,
	}
}
