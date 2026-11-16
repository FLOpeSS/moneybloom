// Package travel adapts the US State Department travel-advisory feed (keyless)
// to market.AdvisoryProvider. The feed is a JSON array of per-country
// advisories; Category holds a FIPS 10-4 code (not ISO 3166-1 alpha-2), so we
// translate it to ISO2 here.
package travel

import (
	"context"
	"fmt"
	"html"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

const defaultBase = "https://cadataapi.state.gov/api"

type Provider struct {
	hc   *httpx.Client
	base string
}

func New(hc *httpx.Client) *Provider { return &Provider{hc: hc, base: defaultBase} }

func (p *Provider) Name() string { return "travel" }

var _ market.AdvisoryProvider = (*Provider)(nil)

// advisoryItem mirrors one element of the feed array.
type advisoryItem struct {
	Title     string   `json:"Title"`
	Link      string   `json:"Link"`
	Category  []string `json:"Category"`
	Summary   string   `json:"Summary"` // HTML
	Published string   `json:"Published"`
	Updated   string   `json:"Updated"`
}

// Advisories returns every country's advisory keyed by ISO2. FIPS category
// codes are translated to ISO2; entries with an unknown or empty code are
// skipped.
func (p *Provider) Advisories(ctx context.Context) (map[string]market.TravelAdvisory, error) {
	var items []advisoryItem
	if err := p.hc.GetJSON(ctx, httpx.Request{URL: p.base + "/TravelAdvisories"}, &items); err != nil {
		return nil, err
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("travel: empty or invalid feed")
	}

	out := make(map[string]market.TravelAdvisory, len(items))
	for _, it := range items {
		level, ok := parseLevel(it.Title)
		if !ok {
			continue
		}
		updated := parseTime(it.Updated)
		if updated.IsZero() {
			updated = parseTime(it.Published)
		}
		adv := market.TravelAdvisory{
			Code:    "", // filled per mapped ISO2 below
			Level:   level,
			Title:   strings.TrimSpace(it.Title),
			Summary: truncateWords(cleanSummary(it.Summary), maxSummary),
			URL:     it.Link,
			Updated: updated,
			Source:  p.Name(),
		}
		for _, fips := range it.Category {
			iso, ok := market.FIPSToISO2[strings.ToUpper(strings.TrimSpace(fips))]
			if !ok || iso == "" {
				continue
			}
			adv.Code = iso
			out[iso] = adv
		}
	}
	return out, nil
}

// parseLevel extracts the digit that follows "Level " in a title such as
// "Iran - Level 4: Do Not Travel".
func parseLevel(title string) (int, bool) {
	i := strings.Index(title, "Level ")
	if i < 0 {
		return 0, false
	}
	j := i + len("Level ")
	if j >= len(title) || title[j] < '1' || title[j] > '4' {
		return 0, false
	}
	return int(title[j] - '0'), true
}

// parseTime parses an RFC 3339 timestamp from the feed.
func parseTime(s string) time.Time {
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

const maxSummary = 600

// cleanSummary strips HTML tags (each tag becomes a single space), decodes
// entities and collapses runs of whitespace.
func cleanSummary(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inTag := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '<':
			inTag = true
			b.WriteByte(' ')
		case inTag:
			if c == '>' {
				inTag = false
			}
		default:
			b.WriteByte(c)
		}
	}
	s = html.UnescapeString(b.String())
	return strings.Join(strings.FieldsFunc(s, unicode.IsSpace), " ")
}

// truncateWords cuts s to at most max runes, snapping back to a word boundary
// and appending an ellipsis.
func truncateWords(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)[:max]
	for i := len(r) - 1; i >= 0; i-- {
		if unicode.IsSpace(r[i]) {
			r = r[:i]
			break
		}
	}
	return strings.TrimSpace(string(r)) + "…"
}
