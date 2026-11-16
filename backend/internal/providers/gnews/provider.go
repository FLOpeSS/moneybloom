// Package gnews adapts the Google News RSS search feed (keyless) to
// market.CountryNewsProvider.
package gnews

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
)

const defaultBase = "https://news.google.com/rss/search"

// Provider implements market.CountryNewsProvider, market.LocalNewsProvider and
// market.NewsSearchProvider.
type Provider struct {
	hc   *httpx.Client
	base string
}

func New(hc *httpx.Client) *Provider { return &Provider{hc: hc, base: defaultBase} }

func (p *Provider) Name() string { return "gnews" }

var _ market.CountryNewsProvider = (*Provider)(nil)
var _ market.LocalNewsProvider = (*Provider)(nil)
var _ market.NewsSearchProvider = (*Provider)(nil)

// edition is one country's Google News edition: language, region, ceid and the
// country's own-language name used as the search term.
type edition struct {
	hl         string
	gl         string
	ceid       string
	nativeName string
}

// editions maps ISO2 → Google News edition. Countries absent from this table
// fall back to the English feed in CountryLocalNews.
var editions = map[string]edition{
	"BR": {"pt-BR", "BR", "BR:pt-419", "Brasil"},
	"PT": {"pt-PT", "PT", "PT:pt-150", "Portugal"},
	"MX": {"es-419", "MX", "MX:es-419", "México"},
	"AR": {"es-419", "AR", "AR:es-419", "Argentina"},
	"CO": {"es-419", "CO", "CO:es-419", "Colombia"},
	"CL": {"es-419", "CL", "CL:es-419", "Chile"},
	"PE": {"es-419", "PE", "PE:es-419", "Perú"},
	"VE": {"es-419", "VE", "VE:es-419", "Venezuela"},
	"ES": {"es", "ES", "ES:es", "España"},
	"FR": {"fr", "FR", "FR:fr", "France"},
	"CA": {"fr", "CA", "CA:fr", "Canada"},
	"CH": {"de", "CH", "CH:de", "Schweiz"},
	"AT": {"de", "AT", "AT:de", "Österreich"},
	"DE": {"de", "DE", "DE:de", "Deutschland"},
	"BE": {"fr", "BE", "BE:fr", "Belgique"},
	"IT": {"it", "IT", "IT:it", "Italia"},
	"NL": {"nl", "NL", "NL:nl", "Nederland"},
	"SE": {"sv", "SE", "SE:sv", "Sverige"},
	"NO": {"no", "NO", "NO:no", "Norge"},
	"DK": {"da", "DK", "DK:da", "Danmark"},
	"FI": {"fi", "FI", "FI:fi", "Suomi"},
	"PL": {"pl", "PL", "PL:pl", "Polska"},
	"CZ": {"cs", "CZ", "CZ:cs", "Česko"},
	"GR": {"el", "GR", "GR:el", "Ελλάδα"},
	"RO": {"ro", "RO", "RO:ro", "România"},
	"HU": {"hu", "HU", "HU:hu", "Magyarország"},
	"BG": {"bg", "BG", "BG:bg", "България"},
	"RS": {"sr", "RS", "RS:sr", "Србија"},
	"HR": {"hr", "HR", "HR:hr", "Hrvatska"},
	"RU": {"ru", "RU", "RU:ru", "Россия"},
	"UA": {"uk", "UA", "UA:uk", "Україна"},
	"TR": {"tr", "TR", "TR:tr", "Türkiye"},
	"IL": {"he", "IL", "IL:he", "ישראל"},
	"SA": {"ar", "SA", "SA:ar", "السعودية"},
	"EG": {"ar", "EG", "EG:ar", "مصر"},
	"AE": {"ar", "AE", "AE:ar", "الإمارات"},
	"MA": {"ar", "MA", "MA:ar", "المغرب"},
	"IN": {"hi", "IN", "IN:hi", "भारत"},
	"ID": {"id", "ID", "ID:id", "Indonesia"},
	"JP": {"ja", "JP", "JP:ja", "日本"},
	"KR": {"ko", "KR", "KR:ko", "대한민국"},
	"CN": {"zh-CN", "CN", "CN:zh-Hans", "中国"},
	"TW": {"zh-TW", "TW", "TW:zh-Hant", "台灣"},
	"HK": {"zh-HK", "HK", "HK:zh-Hant", "香港"},
	"TH": {"th", "TH", "TH:th", "ประเทศไทย"},
	"VN": {"vi", "VN", "VN:vi", "Việt Nam"},
	"PH": {"fil", "PH", "PH:fil", "Pilipinas"},
	"MY": {"ms", "MY", "MY:ms", "Malaysia"},
	"SG": {"en-SG", "SG", "SG:en", "Singapore"},
	"AU": {"en-AU", "AU", "AU:en", "Australia"},
	"NZ": {"en-NZ", "NZ", "NZ:en", "New Zealand"},
	"GB": {"en-GB", "GB", "GB:en", "United Kingdom"},
	"IE": {"en-IE", "IE", "IE:en", "Ireland"},
	"ZA": {"en-ZA", "ZA", "ZA:en", "South Africa"},
	"NG": {"en-NG", "NG", "NG:en", "Nigeria"},
}

// countryDisplayNames maps awkward World Bank names to a phrase that yields
// useful Google News results. Unmapped names pass through unchanged.
var countryDisplayNames = map[string]string{
	"Korea, Rep.":               "South Korea",
	"Russian Federation":        "Russia",
	"Iran, Islamic Rep.":        "Iran",
	"Egypt, Arab Rep.":          "Egypt",
	"Turkiye":                   "Turkey",
	"Viet Nam":                  "Vietnam",
	"Venezuela, RB":             "Venezuela",
	"Yemen, Rep.":               "Yemen",
	"Congo, Dem. Rep.":          "DR Congo",
	"Lao PDR":                   "Laos",
	"Syrian Arab Republic":      "Syria",
	"Slovak Republic":           "Slovakia",
	"Hong Kong SAR, China":      "Hong Kong",
	"Gambia, The":               "Gambia",
	"Bahamas, The":              "Bahamas",
	"Micronesia, Fed. Sts.":     "Micronesia",
	"Korea, Dem. People's Rep.": "North Korea",
	"Kyrgyz Republic":           "Kyrgyzstan",
	"Brunei Darussalam":         "Brunei",
}

func displayName(name string) string {
	if n, ok := countryDisplayNames[name]; ok {
		return n
	}
	return name
}

type rssFeed struct {
	Channel struct {
		Items []rssItem `xml:"item"`
	} `xml:"channel"`
}

type rssItem struct {
	Title   string    `xml:"title"`
	Link    string    `xml:"link"`
	PubDate string    `xml:"pubDate"`
	Source  rssSource `xml:"source"`
}

type rssSource struct {
	URL  string `xml:"url,attr"`
	Name string `xml:",chardata"`
}

// CountryNews returns the latest news about one country (English edition),
// newest first, capped at limit. An empty feed is market.ErrNotFound.
func (p *Provider) CountryNews(ctx context.Context, c market.Country, limit int) ([]market.NewsItem, error) {
	q := fmt.Sprintf("\"%s\" when:7d", displayName(c.Name))
	u := fmt.Sprintf("%s?q=%s&hl=en-US&gl=US&ceid=US:en", p.base, url.QueryEscape(q))
	return p.fetchNews(ctx, u, limit)
}

// CountryLocalNews returns news about one country from the country's own
// Google News edition, keyed by ISO2. Countries without a mapped edition fall
// back to the English CountryNews feed.
func (p *Provider) CountryLocalNews(ctx context.Context, c market.Country, limit int) ([]market.NewsItem, error) {
	e, ok := editions[strings.ToUpper(strings.TrimSpace(c.Code))]
	if !ok {
		return p.CountryNews(ctx, c, limit)
	}
	q := fmt.Sprintf("%s when:7d", e.nativeName)
	u := fmt.Sprintf("%s?q=%s&hl=%s&gl=%s&ceid=%s", p.base, url.QueryEscape(q), e.hl, e.gl, e.ceid)
	return p.fetchNews(ctx, u, limit)
}

// SearchNews searches the English edition for a free-text query.
func (p *Provider) SearchNews(ctx context.Context, q string, limit int) ([]market.NewsItem, error) {
	query := fmt.Sprintf("%s when:7d", strings.TrimSpace(q))
	u := fmt.Sprintf("%s?q=%s&hl=en-US&gl=US&ceid=US:en", p.base, url.QueryEscape(query))
	return p.fetchNews(ctx, u, limit)
}

// fetchNews fetches and parses one Google News RSS feed, newest first, capped
// at limit.
func (p *Provider) fetchNews(ctx context.Context, u string, limit int) ([]market.NewsItem, error) {
	body, err := p.hc.Get(ctx, httpx.Request{
		URL:     u,
		Headers: map[string]string{"Accept": "application/rss+xml, application/xml"},
	})
	if err != nil {
		return nil, err
	}

	var feed rssFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		return nil, fmt.Errorf("gnews: decode feed: %w", err)
	}

	items := make([]market.NewsItem, 0, len(feed.Channel.Items))
	for _, it := range feed.Channel.Items {
		ni, ok := toNewsItem(it)
		if !ok {
			continue
		}
		items = append(items, ni)
	}
	if len(items) == 0 {
		return nil, market.ErrNotFound
	}

	sort.Slice(items, func(i, j int) bool { return items[i].Published.After(items[j].Published) })
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

func toNewsItem(it rssItem) (market.NewsItem, bool) {
	if strings.TrimSpace(it.Link) == "" {
		return market.NewsItem{}, false
	}
	pub, err := parsePubDate(it.PubDate)
	if err != nil {
		return market.NewsItem{}, false
	}

	title := strings.TrimSpace(it.Title)
	source := strings.TrimSpace(it.Source.Name)
	// Google appends " - Publisher" to the title; drop it when it matches <source>.
	if source != "" {
		if t := strings.TrimSuffix(title, " - "+source); t != title {
			title = strings.TrimSpace(t)
		}
	}

	return market.NewsItem{
		ID:        newsID(it.Link),
		Title:     title,
		URL:       it.Link,
		Publisher: source,
		Published: pub.UTC(),
		Source:    "gnews",
	}, true
}

func parsePubDate(s string) (time.Time, error) {
	for _, layout := range []string{time.RFC1123, time.RFC1123Z, time.RFC822, time.RFC822Z} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("gnews: unparsed pubDate %q", s)
}

// newsID is a short stable hash of the article URL.
func newsID(link string) string {
	sum := sha256.Sum256([]byte(link))
	return hex.EncodeToString(sum[:6])
}
