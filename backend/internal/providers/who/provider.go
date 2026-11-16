// Package who adapts WHO Disease Outbreak News (keyless, OData JSON) to
// market.EventFeedProvider. Each notice is placed to a country via its title's
// trailing location and market.CountryCentroid.
package who

import (
	"context"
	"strings"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

const defaultBase = "https://www.who.int/api/news/diseaseoutbreaknews"

// lookbackDays is how far back the provider looks, regardless of `since`.
// Outbreak notices are sparse, so a wider window gives the service more
// candidates to filter down from its own shorter window.
const lookbackDays = 90

type Provider struct {
	hc   *httpx.Client
	base string
	now  func() time.Time
}

func New(hc *httpx.Client) *Provider {
	return &Provider{hc: hc, base: defaultBase, now: time.Now}
}

func (p *Provider) Name() string { return "who" }

var _ market.EventFeedProvider = (*Provider)(nil)

// Events returns recent WHO Disease Outbreak News placed to a single country.
// Notices that cannot be resolved to one country (multi-country, regional,
// "global situation") are skipped silently.
func (p *Provider) Events(ctx context.Context, _ time.Time) ([]market.GeoEvent, error) {
	cutoff := p.now().UTC().AddDate(0, 0, -lookbackDays)

	var resp whoResponse
	if err := p.hc.GetJSON(ctx, httpx.Request{URL: p.base + "?$orderby=PublicationDate%20desc&$top=60"}, &resp); err != nil {
		return nil, err
	}

	out := make([]market.GeoEvent, 0, len(resp.Value))
	for _, it := range resp.Value {
		pub, err := time.Parse(time.RFC3339, it.PublicationDate)
		if err != nil {
			continue
		}
		pub = pub.UTC()
		if pub.Before(cutoff) {
			continue
		}
		code := market.CountryCodeByName(countryFromTitle(it.Title))
		if code == "" {
			continue
		}
		centroid, ok := market.CountryCentroid[code]
		if !ok {
			continue
		}
		out = append(out, market.GeoEvent{
			ID:       "who:" + it.UrlName,
			Kind:     "outbreak",
			Title:    it.Title,
			Time:     pub,
			Lat:      centroid[0],
			Lon:      centroid[1],
			Country:  code,
			Severity: diseaseSeverity(it.Title),
			URL:      "https://www.who.int/emergencies/disease-outbreak-news/item/" + it.UrlName,
			Source:   p.Name(),
			Approx:   true,
		})
	}
	return out, nil
}

type whoResponse struct {
	Value []whoItem `json:"value"`
}

type whoItem struct {
	Title           string `json:"Title"`
	PublicationDate string `json:"PublicationDate"`
	UrlName         string `json:"UrlName"`
}

// countryFromTitle returns the location after the last " - " / " – " / " — "
// separator. A dash followed by a space is treated as a separator, so the
// no-leading-space form ("Marburg virus disease- Ethiopia") works too, while
// hyphenated country names ("Timor-Leste") are preserved.
func countryFromTitle(title string) string {
	s := strings.ReplaceAll(title, "\u2013", "-")
	s = strings.ReplaceAll(s, "\u2014", "-")
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == '-' && i+1 < len(s) && s[i+1] == ' ' {
			return strings.TrimSpace(s[i+1:])
		}
	}
	return ""
}

// diseaseSeverity is "high" for the diseases WHO flags as most dangerous,
// "medium" otherwise.
func diseaseSeverity(title string) string {
	t := strings.ToLower(title)
	for _, term := range []string{
		"ebola", "marburg", "plague", "cholera", "mers",
		"middle east respiratory syndrome", "nipah",
		"avian influenza", "h5n1", "yellow fever",
	} {
		if strings.Contains(t, term) {
			return "high"
		}
	}
	if strings.Contains(t, "mpox") && strings.Contains(t, "clade i") && !strings.Contains(t, "clade ii") {
		return "high"
	}
	return "medium"
}
