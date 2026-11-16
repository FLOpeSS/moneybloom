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
	"moneybloom/internal/providers/coingecko"
	"moneybloom/internal/providers/finnhub"
	"moneybloom/internal/providers/frankfurter"
	"moneybloom/internal/providers/fred"
	"moneybloom/internal/providers/nasdaq"
	"moneybloom/internal/providers/sec"
	"moneybloom/internal/providers/treasury"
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
		frankfurter.New(hc),
	}
	svc := service.New(cache.New(), providers...)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	hub := stream.New(svc, 3*time.Second)
	go hub.Run(ctx)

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
