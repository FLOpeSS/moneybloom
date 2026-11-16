// Package api is the HTTP surface: JSON endpoints under /api, an SSE quote
// stream, and the embedded frontend for everything else.
package api

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"moneybloom/internal/market"
	"moneybloom/internal/service"
	"moneybloom/internal/stream"
)

type Server struct {
	svc     *service.Service
	hub     *stream.Hub
	started time.Time
}

// Handler builds the full router. static is the built frontend (may be nil);
// devProxy, if non-empty, proxies non-API paths to a Vite dev server instead.
func Handler(svc *service.Service, hub *stream.Hub, static fs.FS, devProxy string) http.Handler {
	s := &Server{svc: svc, hub: hub, started: time.Now()}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/status", s.marketStatus)
	mux.HandleFunc("GET /api/search", s.search)
	mux.HandleFunc("GET /api/quotes", s.quotes)
	mux.HandleFunc("GET /api/chart/{symbol}", s.chart)
	mux.HandleFunc("GET /api/news", s.news)
	mux.HandleFunc("GET /api/profile/{symbol}", s.profile)
	mux.HandleFunc("GET /api/financials/{symbol}", s.financials)
	mux.HandleFunc("GET /api/filings/{symbol}", s.filings)
	mux.HandleFunc("GET /api/movers", s.movers)
	mux.HandleFunc("GET /api/macro/{id}", s.macro)
	mux.HandleFunc("GET /api/yieldcurve", s.yieldCurve)
	mux.HandleFunc("GET /api/fx", s.fx)
	mux.HandleFunc("GET /api/crypto", s.cryptoMarkets)
	mux.HandleFunc("GET /api/crypto/{id}/chart", s.cryptoChart)
	mux.HandleFunc("GET /api/earnings", s.earnings)
	mux.HandleFunc("GET /api/fx/currencies", s.currencies)
	mux.HandleFunc("GET /api/economy/countries", s.countries)
	mux.HandleFunc("GET /api/economy/country/{code}", s.countryEconomy)
	mux.HandleFunc("GET /api/economy/world", s.worldEconomies)
	mux.HandleFunc("GET /api/intel/advisories", s.advisories)
	mux.HandleFunc("GET /api/intel/events", s.events)
	mux.HandleFunc("GET /api/intel/status", s.statuses)
	mux.HandleFunc("GET /api/intel/search", s.osintSearch)
	mux.HandleFunc("GET /api/intel/sanctions/map", s.sanctionsMap)
	mux.HandleFunc("GET /api/intel/sanctions/search", s.sanctionsSearch)
	mux.HandleFunc("GET /api/intel/{code}/events", s.countryEvents)
	mux.HandleFunc("GET /api/intel/{code}/sanctions", s.countrySanctions)
	mux.HandleFunc("GET /api/intel/{code}/air", s.airTraffic)
	mux.HandleFunc("GET /api/intel/{code}/profile", s.countryProfile)
	mux.HandleFunc("GET /api/intel/{code}/alerts", s.countryAlerts)
	mux.HandleFunc("GET /api/intel/{code}/news", s.countryNews)
	mux.HandleFunc("GET /api/stream", s.stream)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeErr(w, http.StatusNotFound, "unknown endpoint")
	})

	switch {
	case devProxy != "":
		u, err := url.Parse(devProxy)
		if err == nil {
			mux.Handle("/", httputil.NewSingleHostReverseProxy(u))
		}
	case static != nil:
		mux.Handle("/", spa(static))
	default:
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprintln(w, "MoneyBloom API is running, but the UI is not built into this binary.\nRun ./mb build (or ./mb dev for hot reload).")
		})
	}
	return logRequests(gzipMiddleware(mux))
}

// ---- handlers ---------------------------------------------------------------

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{
		"uptimeSec":    int(time.Since(s.started).Seconds()),
		"cacheEntries": s.svc.CacheEntries(),
		"providers":    s.svc.Health(),
	})
}

func (s *Server) marketStatus(w http.ResponseWriter, r *http.Request) {
	v, err := s.svc.MarketStatus(r.Context())
	respond(w, v, err)
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, []market.SearchResult{})
		return
	}
	v, err := s.svc.Search(r.Context(), q, intParam(r, "limit", 12, 1, 50))
	respond(w, v, err)
}

func (s *Server) quotes(w http.ResponseWriter, r *http.Request) {
	syms := splitSymbols(r.URL.Query().Get("symbols"))
	if len(syms) == 0 {
		writeErr(w, http.StatusBadRequest, "symbols is required, e.g. ?symbols=AAPL,MSFT")
		return
	}
	v, err := s.svc.Quotes(r.Context(), syms)
	respond(w, v, err)
}

func (s *Server) chart(w http.ResponseWriter, r *http.Request) {
	rg := market.Range(strings.ToLower(r.URL.Query().Get("range")))
	if rg == "" {
		rg = market.Range6M
	}
	if !market.ValidRange(rg) {
		writeErr(w, http.StatusBadRequest, "range must be one of 1d,5d,1m,6m,ytd,1y,5y,max")
		return
	}
	v, err := s.svc.Chart(r.Context(), r.PathValue("symbol"), rg)
	respond(w, v, err)
}

func (s *Server) news(w http.ResponseWriter, r *http.Request) {
	v, err := s.svc.News(r.Context(), r.URL.Query().Get("symbol"), intParam(r, "limit", 30, 1, 100))
	respond(w, v, err)
}

func (s *Server) profile(w http.ResponseWriter, r *http.Request) {
	v, err := s.svc.Profile(r.Context(), r.PathValue("symbol"))
	respond(w, v, err)
}

func (s *Server) financials(w http.ResponseWriter, r *http.Request) {
	annual := r.URL.Query().Get("freq") != "quarterly"
	v, err := s.svc.Financials(r.Context(), r.PathValue("symbol"), annual)
	respond(w, v, err)
}

func (s *Server) filings(w http.ResponseWriter, r *http.Request) {
	v, err := s.svc.Filings(r.Context(), r.PathValue("symbol"), intParam(r, "limit", 40, 1, 200))
	respond(w, v, err)
}

func (s *Server) movers(w http.ResponseWriter, r *http.Request) {
	v, err := s.svc.Movers(r.Context())
	respond(w, v, err)
}

func (s *Server) macro(w http.ResponseWriter, r *http.Request) {
	from := time.Now().AddDate(-10, 0, 0)
	if f := r.URL.Query().Get("from"); f != "" {
		t, err := time.Parse("2006-01-02", f)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "from must be YYYY-MM-DD")
			return
		}
		from = t
	}
	v, err := s.svc.Macro(r.Context(), r.PathValue("id"), from)
	respond(w, v, err)
}

func (s *Server) yieldCurve(w http.ResponseWriter, r *http.Request) {
	v, err := s.svc.YieldCurve(r.Context())
	respond(w, v, err)
}

func (s *Server) fx(w http.ResponseWriter, r *http.Request) {
	base := r.URL.Query().Get("base")
	if base == "" {
		base = "USD"
	}
	v, err := s.svc.FX(r.Context(), base)
	respond(w, v, err)
}

func (s *Server) cryptoMarkets(w http.ResponseWriter, r *http.Request) {
	vs := r.URL.Query().Get("vs")
	if vs == "" {
		vs = "usd"
	}
	v, err := s.svc.CryptoMarkets(r.Context(), vs, intParam(r, "limit", 50, 1, 250))
	respond(w, v, err)
}

func (s *Server) cryptoChart(w http.ResponseWriter, r *http.Request) {
	v, err := s.svc.CryptoChart(r.Context(), r.PathValue("id"), intParam(r, "days", 30, 0, 3650))
	respond(w, v, err)
}

func (s *Server) earnings(w http.ResponseWriter, r *http.Request) {
	d := r.URL.Query().Get("date")
	if d == "" {
		d = time.Now().Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", d); err != nil {
		writeErr(w, http.StatusBadRequest, "date must be YYYY-MM-DD")
		return
	}
	v, err := s.svc.Earnings(r.Context(), d)
	respond(w, v, err)
}

func (s *Server) currencies(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, s.svc.Currencies())
}

func (s *Server) countries(w http.ResponseWriter, r *http.Request) {
	v, err := s.svc.Countries(r.Context())
	respond(w, v, err)
}

func (s *Server) countryEconomy(w http.ResponseWriter, r *http.Request) {
	v, err := s.svc.CountryEconomy(r.Context(), r.PathValue("code"))
	respond(w, v, err)
}

func (s *Server) worldEconomies(w http.ResponseWriter, r *http.Request) {
	v, err := s.svc.WorldEconomies(r.Context())
	respond(w, v, err)
}

func (s *Server) advisories(w http.ResponseWriter, r *http.Request) {
	v, err := s.svc.Advisories(r.Context())
	respond(w, v, err)
}

func (s *Server) countryProfile(w http.ResponseWriter, r *http.Request) {
	v, err := s.svc.CountryProfile(r.Context(), r.PathValue("code"))
	respond(w, v, err)
}

func (s *Server) countryAlerts(w http.ResponseWriter, r *http.Request) {
	v, err := s.svc.CountryAlerts(r.Context(), r.PathValue("code"))
	respond(w, v, err)
}

func (s *Server) countryNews(w http.ResponseWriter, r *http.Request) {
	v, err := s.svc.CountryNews(r.Context(), r.PathValue("code"), intParam(r, "limit", 30, 1, 100), r.URL.Query().Get("local") == "1")
	respond(w, v, err)
}

// since parses "24h", "7d", "30d" (default 7d, max 30d).
func sinceParam(r *http.Request) time.Time {
	d := 7 * 24 * time.Hour
	switch v := r.URL.Query().Get("since"); {
	case strings.HasSuffix(v, "h"):
		if n, err := strconv.Atoi(strings.TrimSuffix(v, "h")); err == nil {
			d = time.Duration(n) * time.Hour
		}
	case strings.HasSuffix(v, "d"):
		if n, err := strconv.Atoi(strings.TrimSuffix(v, "d")); err == nil {
			d = time.Duration(n) * 24 * time.Hour
		}
	}
	d = min(max(d, time.Hour), 30*24*time.Hour)
	return time.Now().Add(-d)
}

func kindsParam(r *http.Request) []string {
	var out []string
	for _, k := range strings.Split(r.URL.Query().Get("kinds"), ",") {
		if k = strings.TrimSpace(strings.ToLower(k)); k != "" {
			out = append(out, k)
		}
	}
	return out
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	v, err := s.svc.Events(r.Context(), sinceParam(r), kindsParam(r))
	respond(w, v, err)
}

func (s *Server) countryEvents(w http.ResponseWriter, r *http.Request) {
	v, err := s.svc.CountryEvents(r.Context(), r.PathValue("code"), sinceParam(r), kindsParam(r))
	respond(w, v, err)
}

func (s *Server) statuses(w http.ResponseWriter, r *http.Request) {
	codes := splitSymbols(r.URL.Query().Get("codes"))
	if len(codes) == 0 {
		writeErr(w, http.StatusBadRequest, "codes is required, e.g. ?codes=BR,UA")
		return
	}
	if len(codes) > 60 {
		codes = codes[:60]
	}
	v, err := s.svc.CountryStatuses(r.Context(), codes)
	respond(w, v, err)
}

func (s *Server) osintSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) < 2 {
		writeErr(w, http.StatusBadRequest, "q must be at least 2 characters")
		return
	}
	v, err := s.svc.IntelSearch(r.Context(), q)
	respond(w, v, err)
}

func (s *Server) sanctionsMap(w http.ResponseWriter, r *http.Request) {
	v, err := s.svc.SanctionsMap(r.Context())
	respond(w, v, err)
}

func (s *Server) sanctionsSearch(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) < 2 {
		writeErr(w, http.StatusBadRequest, "q must be at least 2 characters")
		return
	}
	v, err := s.svc.SearchSanctions(r.Context(), q, intParam(r, "limit", 30, 1, 200))
	respond(w, v, err)
}

func (s *Server) countrySanctions(w http.ResponseWriter, r *http.Request) {
	v, err := s.svc.CountrySanctions(r.Context(), r.PathValue("code"))
	respond(w, v, err)
}

func (s *Server) airTraffic(w http.ResponseWriter, r *http.Request) {
	v, err := s.svc.AirTraffic(r.Context(), r.PathValue("code"))
	respond(w, v, err)
}

// stream: GET /api/stream?symbols=AAPL,MSFT  → text/event-stream of
// `event: quotes` / `data: [Quote,…]`, plus a comment heartbeat every 15s.
func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	syms := splitSymbols(r.URL.Query().Get("symbols"))
	if len(syms) == 0 {
		writeErr(w, http.StatusBadRequest, "symbols is required")
		return
	}
	if len(syms) > 300 {
		syms = syms[:300]
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, "retry: 3000\n\n")
	flusher.Flush()

	sub := s.hub.Subscribe(syms)
	defer s.hub.Unsubscribe(sub)
	hb := time.NewTicker(15 * time.Second)
	defer hb.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-hb.C:
			fmt.Fprint(w, ": hb\n\n")
		case qs := <-sub.C:
			b, _ := json.Marshal(qs)
			fmt.Fprintf(w, "event: quotes\ndata: %s\n\n", b)
		}
		flusher.Flush()
	}
}

// ---- helpers ----------------------------------------------------------------

func respond(w http.ResponseWriter, v any, err error) {
	switch {
	case err == nil:
		writeJSON(w, v)
	case errors.Is(err, market.ErrNotFound):
		writeErr(w, http.StatusNotFound, "no data found")
	case errors.Is(err, market.ErrUnsupported):
		writeErr(w, http.StatusNotImplemented, "no configured data source can answer this")
	case errors.Is(err, market.ErrRateLimited):
		writeErr(w, http.StatusServiceUnavailable, "data source is rate limiting us; retrying shortly")
	case errors.Is(err, context.Canceled):
		// client went away; nothing to report
	default:
		slog.Warn("request failed", "err", err)
		writeErr(w, http.StatusBadGateway, "upstream data source failed")
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

func intParam(r *http.Request, name string, def, lo, hi int) int {
	v, err := strconv.Atoi(r.URL.Query().Get(name))
	if err != nil {
		return def
	}
	return max(lo, min(hi, v))
}

func splitSymbols(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.ToUpper(strings.TrimSpace(p)); p != "" && len(p) <= 24 {
			out = append(out, p)
		}
	}
	return out
}

// spa serves static files, falling back to index.html for client routes.
func spa(static fs.FS) http.Handler {
	files := http.FileServerFS(static)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p != "" {
			if _, err := fs.Stat(static, p); err == nil {
				if strings.HasPrefix(p, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, static, "index.html")
	})
}

// ---- middleware -------------------------------------------------------------

var gzPool = sync.Pool{New: func() any { w, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed); return w }}

type gzipWriter struct {
	http.ResponseWriter
	gz *gzip.Writer
}

func (g *gzipWriter) Write(b []byte) (int, error) { return g.gz.Write(b) }

func gzipMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/stream" || !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") ||
			(!strings.HasPrefix(r.URL.Path, "/api/") && strings.HasPrefix(r.URL.Path, "/assets/") && hasBinaryExt(r.URL.Path)) {
			next.ServeHTTP(w, r)
			return
		}
		gz := gzPool.Get().(*gzip.Writer)
		gz.Reset(w)
		defer func() { gz.Close(); gzPool.Put(gz) }()
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Add("Vary", "Accept-Encoding")
		w.Header().Del("Content-Length")
		next.ServeHTTP(&gzipWriter{ResponseWriter: w, gz: gz}, r)
	})
}

func hasBinaryExt(p string) bool {
	for _, ext := range []string{".woff2", ".woff", ".png", ".jpg", ".webp", ".avif"} {
		if strings.HasSuffix(p, ext) {
			return true
		}
	}
	return false
}

type statusRecorder struct {
	http.ResponseWriter
	code int
}

func (s *statusRecorder) WriteHeader(c int) { s.code = c; s.ResponseWriter.WriteHeader(c) }
func (s *statusRecorder) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api/stream" {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, code: 200}
		next.ServeHTTP(rec, r)
		slog.Debug("api", "path", r.URL.Path, "status", rec.code, "ms", time.Since(start).Milliseconds())
	})
}
