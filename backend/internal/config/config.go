// Package config reads runtime settings from the environment (and an
// optional .env file in the working directory). Every key is optional:
// without keys the app runs on keyless sources only.
package config

import (
	"bufio"
	"os"
	"strings"
)

type Config struct {
	Addr string // listen address, default 127.0.0.1:7777

	// SECUserAgent is required by SEC EDGAR's fair-access policy:
	// "AppName contact@email". EDGAR is disabled when empty.
	SECUserAgent string

	FinnhubKey      string // https://finnhub.io  (free tier)
	FREDKey         string // https://fred.stlouisfed.org/docs/api/api_key.html (optional; keyless CSV used otherwise)
	AlphaVantageKey string // https://www.alphavantage.co (free tier, ~25 req/day)

	DevProxy string // if set (e.g. http://localhost:5173), non-API requests are proxied to Vite
}

func Load() Config {
	loadDotEnv(".env")
	return Config{
		Addr:            env("MB_ADDR", "127.0.0.1:7777"),
		SECUserAgent:    env("SEC_USER_AGENT", ""),
		FinnhubKey:      env("FINNHUB_API_KEY", ""),
		FREDKey:         env("FRED_API_KEY", ""),
		AlphaVantageKey: env("ALPHAVANTAGE_API_KEY", ""),
		DevProxy:        env("MB_DEV_PROXY", ""),
	}
}

func env(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

// loadDotEnv sets variables from KEY=VALUE lines without overriding the
// real environment.
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(strings.TrimPrefix(k, "export "))
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		if _, set := os.LookupEnv(k); !set {
			os.Setenv(k, v)
		}
	}
}
