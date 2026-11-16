package nasdaq

import (
	"math"
	"strconv"
	"strings"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

// nameSuffixes are share-class boilerplate Nasdaq appends to company names.
var nameSuffixes = []string{
	" American Depositary Shares", " American Depositary Share", " Depositary Shares",
	" Common Stock", " Common Shares", " Ordinary Shares", " Class A Ordinary Shares",
}

// cleanName turns "Apple Inc. Common Stock" into "Apple Inc." and
// "Alphabet Inc. Class A Common Stock" into "Alphabet Inc. Class A".
func cleanName(s string) string {
	s = strings.TrimSpace(s)
	for _, suf := range nameSuffixes {
		if strings.HasSuffix(s, suf) {
			return strings.TrimSpace(strings.TrimSuffix(s, suf))
		}
	}
	return s
}

// isJunkMover filters penny stocks, warrants, rights and units out of the
// movers lists — they dominate the raw "most advanced" table every day.
func isJunkMover(q market.Quote) bool {
	if q.Price < 2 {
		return true
	}
	n := strings.ToLower(q.Name)
	for _, w := range []string{"warrant", " right", " unit", "units"} {
		if strings.Contains(n, w) {
			return true
		}
	}
	return false
}

// tidyStats drops empty values and makes raw numbers readable.
func tidyStats(in []market.KeyValue) []market.KeyValue {
	out := in[:0]
	for _, kv := range in {
		v := strings.TrimSpace(kv.Value)
		if v == "" || v == "N/A" || v == "--" || v == "NA" {
			continue
		}
		label := strings.ToLower(kv.Label)
		switch {
		case strings.Contains(label, "market cap"):
			if f, ok := httpx.Num(v); ok && f > 0 {
				v = "$" + compact(f)
			}
		case strings.Contains(label, "volume"):
			if f, ok := httpx.Num(v); ok {
				v = commas(int64(math.Round(f)))
			}
		}
		out = append(out, market.KeyValue{Label: kv.Label, Value: v})
	}
	return out
}

func compact(f float64) string {
	switch a := math.Abs(f); {
	case a >= 1e12:
		return strconv.FormatFloat(f/1e12, 'f', 2, 64) + "T"
	case a >= 1e9:
		return strconv.FormatFloat(f/1e9, 'f', 2, 64) + "B"
	case a >= 1e6:
		return strconv.FormatFloat(f/1e6, 'f', 2, 64) + "M"
	}
	return commas(int64(f))
}

func commas(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	if neg {
		return "-" + b.String()
	}
	return b.String()
}
