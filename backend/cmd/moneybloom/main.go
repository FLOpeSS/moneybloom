// Command moneybloom runs the MoneyBloom market terminal: a single binary
// serving the JSON API, the live quote stream and the embedded web UI.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"moneybloom/internal/api"
	"moneybloom/internal/cache"
	"moneybloom/internal/config"
	"moneybloom/internal/httpx"
	"moneybloom/internal/market"
	"moneybloom/internal/providers/alphavantage"
	"moneybloom/internal/providers/bis"
	"moneybloom/internal/providers/coingecko"
	"moneybloom/internal/providers/currencyapi"
	"moneybloom/internal/providers/eonet"
	"moneybloom/internal/providers/finnhub"
	"moneybloom/internal/providers/frankfurter"
	"moneybloom/internal/providers/fred"
	"moneybloom/internal/providers/gdacs"
	"moneybloom/internal/providers/gdelt"
	"moneybloom/internal/providers/gnews"
	"moneybloom/internal/providers/ioda"
	"moneybloom/internal/providers/nasdaq"
	"moneybloom/internal/providers/ofac"
	"moneybloom/internal/providers/opensky"
	"moneybloom/internal/providers/owid"
	"moneybloom/internal/providers/sec"
	"moneybloom/internal/providers/travel"
	"moneybloom/internal/providers/treasury"
	"moneybloom/internal/providers/usgs"
	"moneybloom/internal/providers/who"
	"moneybloom/internal/providers/wikidata"
	"moneybloom/internal/providers/worldbank"
	"moneybloom/internal/providers/yahoo"
	"moneybloom/internal/service"
	"moneybloom/internal/stream"
	"moneybloom/internal/web"
)

func main() {
	debug := flag.Bool("debug", false, "verbose logging")
	flag.Parse()
	level := slog.LevelInfo
	if *debug {
		level = slog.LevelDebug
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})))

	cfg := config.Load()
	hc := httpx.New()

	// Priority order matters: for each capability the first provider that
	// implements it is tried first, later ones are fallbacks.
	providers := []market.Named{
		finnhub.New(hc, cfg.FinnhubKey), // keyed sources first when configured: faster, documented
		nasdaq.New(hc),
		coingecko.New(hc),
		yahoo.New(hc),
		alphavantage.New(hc, cfg.AlphaVantageKey),
		sec.New(hc, cfg.SECUserAgent),
		fred.New(hc, cfg.FREDKey),
		treasury.New(hc),
		frankfurter.New(hc), // FX: 30 majors, daily history since 1999
		currencyapi.New(hc), // FX: 150+ currencies, fallback for exotics
		worldbank.New(hc),   // country economies
		bis.New(hc),         // central-bank policy rates
		wikidata.New(hc),    // country fact sheets
		travel.New(hc),      // travel advisories
		gdacs.New(hc),       // disaster alerts
		usgs.New(hc),        // earthquakes
		gnews.New(hc),       // country news
		owid.New(hc),        // governance indices
		gdelt.New(hc),       // conflict & protest signals (news-derived)
		ioda.New(hc),        // internet outages
		eonet.New(hc),       // natural events (storms, wildfires, volcanoes)
		who.New(hc),         // disease outbreaks
		ofac.New(hc),        // sanctions
		opensky.New(hc),     // live air traffic
	}
	svc := service.New(cache.New(), providers...)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	hub := stream.New(svc, 3*time.Second)
	go hub.Run(ctx)
	go svc.Warm(ctx) // background: world economies + major countries

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           api.Handler(svc, hub, web.FS(), cfg.DevProxy),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()

	fmt.Printf("\n  MoneyBloom  →  http://%s\n\n", cfg.Addr)
	if cfg.SECUserAgent == "" {
		slog.Info("SEC filings disabled: set SEC_USER_AGENT=\"MoneyBloom you@example.com\" in .env")
	}
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}
}
