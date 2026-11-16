// Package httpx is the one shared outbound HTTP client. Providers must use it
// (not http.DefaultClient) so timeouts, connection reuse, UA and status
// mapping are consistent.
package httpx

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"moneybloom/internal/market"
)

// BrowserUA is accepted by public endpoints that reject non-browser clients
// (Nasdaq, Yahoo). SEC requires its own UA — see config.SECUserAgent.
const BrowserUA = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36"

type Client struct {
	hc *http.Client
}

func New() *Client {
	tr := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          200,
		MaxIdleConnsPerHost:   32,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 25 * time.Second, // World Bank bulk queries are slow
	}
	return &Client{hc: &http.Client{Transport: tr, Timeout: 30 * time.Second}}
}

// Request describes one outbound call.
type Request struct {
	URL     string
	Headers map[string]string // merged over defaults (UA=BrowserUA, Accept=application/json)
}

// Get performs a GET and returns the body. Non-2xx statuses are mapped:
// 404 → market.ErrNotFound, 429 → market.ErrRateLimited, other → error.
// Body size is capped at 32 MiB.
func (c *Client) Get(ctx context.Context, r Request) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.URL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", BrowserUA)
	req.Header.Set("Accept", "application/json, text/plain, */*")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	for k, v := range r.Headers {
		req.Header.Set(k, v)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return nil, market.ErrNotFound
	case resp.StatusCode == http.StatusTooManyRequests:
		return nil, market.ErrRateLimited
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		snippet := strings.TrimSpace(string(body))
		if len(snippet) > 200 {
			snippet = snippet[:200]
		}
		return nil, fmt.Errorf("GET %s: HTTP %d: %s", redact(r.URL), resp.StatusCode, snippet)
	}
	return body, nil
}

// GetJSON is Get + json.Unmarshal into out.
func (c *Client) GetJSON(ctx context.Context, r Request, out any) error {
	b, err := c.Get(ctx, r)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, out); err != nil {
		return fmt.Errorf("decode %s: %w", redact(r.URL), err)
	}
	return nil
}

// redact strips query strings so API keys never reach logs or error bodies.
func redact(u string) string {
	if i := strings.IndexByte(u, '?'); i >= 0 {
		return u[:i]
	}
	return u
}
