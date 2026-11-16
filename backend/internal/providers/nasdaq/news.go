package nasdaq

import (
	"context"
	"encoding/json"
	"hash/fnv"
	"net/url"
	"strconv"
	"strings"
	"time"

	"moneybloom/internal/market"
)

type newsRow struct {
	Title          string          `json:"title"`
	Created        string          `json:"created"`
	Ago            string          `json:"ago"`
	Publisher      string          `json:"publisher"`
	RelatedSymbols []string        `json:"related_symbols"`
	URL            string          `json:"url"`
	ID             json.RawMessage `json:"id"`
	Description    string          `json:"description"`
}

type newsData struct {
	Rows []newsRow `json:"rows"`
}

func (p *Provider) News(ctx context.Context, symbol string, limit int) ([]market.NewsItem, error) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	if limit <= 0 {
		limit = 10
	}
	if sym != "" {
		if _, _, ok := market.ParseFXPair(sym); ok {
			return nil, market.ErrUnsupported
		}
	}

	var u string
	if sym == "" {
		u = p.wwwURL("/api/news/topic/latestnews?offset=0&limit=" + strconv.Itoa(limit))
	} else {
		q := url.Values{}
		q.Set("q", strings.ToLower(sym)+"|"+p.class(sym))
		q.Set("offset", "0")
		q.Set("limit", strconv.Itoa(limit))
		q.Set("fallback", "true")
		u = p.wwwURL("/api/news/topic/articlebysymbol?") + q.Encode()
	}

	var data newsData
	if err := p.getData(ctx, u, &data); err != nil {
		return nil, err
	}

	out := make([]market.NewsItem, 0, len(data.Rows))
	for _, r := range data.Rows {
		out = append(out, market.NewsItem{
			ID:        newsID(r),
			Title:     strings.TrimSpace(r.Title),
			URL:       absolutize(p.wwwBase, r.URL),
			Publisher: r.Publisher,
			Summary:   strings.TrimSpace(r.Description),
			Symbols:   newsSymbols(r.RelatedSymbols),
			Published: parseCreated(r.Created),
			Source:    p.Name(),
		})
	}
	return out, nil
}

// newsID returns the upstream numeric id, falling back to a hash of the URL.
func newsID(r newsRow) string {
	if len(r.ID) > 0 {
		if s := strings.TrimSpace(string(r.ID)); s != "" && s != "null" && s != "0" {
			return s
		}
	}
	h := fnv.New32a()
	h.Write([]byte(r.URL))
	return strconv.FormatUint(uint64(h.Sum32()), 10)
}

// absolutize prefixes a relative article path with the www host.
func absolutize(base, path string) string {
	if path == "" {
		return ""
	}
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path
	}
	return strings.TrimRight(base, "/") + "/" + strings.TrimLeft(path, "/")
}

// newsSymbols maps "aapl|stocks" entries to upper-case tickers, dropping
// crypto entries whose bare tickers would clash with equities.
func newsSymbols(related []string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, r := range related {
		parts := strings.SplitN(r, "|", 2)
		sym := strings.ToUpper(strings.TrimSpace(parts[0]))
		if sym == "" {
			continue
		}
		if len(parts) == 2 && parts[1] == "crypto" {
			continue
		}
		if seen[sym] {
			continue
		}
		seen[sym] = true
		out = append(out, sym)
	}
	return out
}

func parseCreated(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	if t, err := time.Parse("Jan 2, 2006", s); err == nil {
		return t
	}
	return time.Time{}
}
