# MoneyBloom — architecture & conventions

A fast, keyboard-first market terminal. Go backend (single binary, embedded UI),
React + TypeScript frontend.

```
browser ──HTTP/JSON──▶ api ──▶ service ──▶ cache (TTL + singleflight + SWR)
   ▲                                  └──▶ provider chain (priority order, fallback)
   └──SSE /api/stream ◀── stream.Hub ◀── one batched poll for all subscribed symbols
```

## Backend layout (`backend/`)

| Path | Role |
|---|---|
| `cmd/moneybloom/main.go` | wiring; provider priority order |
| `internal/market/types.go` | **wire contract** — domain types + JSON tags (mirror: `frontend/src/api/types.ts`) |
| `internal/market/provider.go` | capability interfaces + sentinel errors |
| `internal/httpx` | shared HTTP client (`Get`, `GetJSON`), `Num()` parser for "$1,234.5" / "+0.3%" / "1.2B" |
| `internal/cache` | speed layer, generic `cache.Get[T]` |
| `internal/service` | routes requests through provider chains, caching, health/backoff |
| `internal/stream` | SSE quote hub |
| `internal/api` | HTTP handlers |
| `internal/providers/<name>` | one package per upstream source |

## Provider rules (read before writing an adapter)

1. A provider is `type Provider struct` in `internal/providers/<name>/`, constructed by
   the existing `New(...)` in `provider.go`. Implement any subset of the capability
   interfaces in `internal/market/provider.go` as methods on `*Provider`.
   Add a compile-time assertion per capability, e.g. `var _ market.QuoteProvider = (*Provider)(nil)`.
2. Use only `p.hc` (`*httpx.Client`) for HTTP. Never `http.Get` / `http.DefaultClient`.
   Pass extra headers via `httpx.Request{URL:…, Headers:…}`.
3. Return `market.ErrNotFound` when the upstream has no data for the input (unknown symbol,
   `data: null`, empty result). Return `market.ErrUnsupported` when the input is outside what
   this source covers (e.g. crypto symbol to an equities API). Wrap other errors with context.
4. Normalise everything: symbols upper-case; prices as float64 (use `httpx.Num`); percent
   as percent (0.36 means 0.36%); times as `time.Time` (UTC) or unix seconds for candles;
   candles ascending by time. Set `Source` to `p.Name()`.
5. Never log or put API keys in errors (httpx already strips query strings).
6. No new third-party dependencies. Standard library only.
7. Respect ctx; no goroutine leaks. Small in-process maps (e.g. symbol→class, ticker→CIK)
   are fine; guard them with a mutex. Do **not** add your own response caching — the
   service layer caches.
8. Tests: `provider_test.go` using `net/http/httptest` + fixtures in `testdata/` captured
   from the real API (trimmed). To point the provider at the test server, add an unexported
   `base string` field (default the real URL) — tests set it directly.
9. Only touch files inside your own provider package directory. If you believe a shared
   type needs to change, say so in your final report instead of editing it.
10. Check: `cd backend && gofmt -l ./internal/providers/<name> && go vet ./internal/providers/<name>/ && go test ./internal/providers/<name>/`.

## Symbol conventions

- Equities, ETFs: plain ticker `AAPL`, `SPY`, `BRK.B`.
- Indices: Nasdaq index symbols `COMP`, `NDX`, plus anything Nasdaq resolves under `assetclass=index`.
- Crypto: `BTC-USD`, `ETH-USD` (base ticker + `-USD`). CoinGecko maps these to its ids.
- Quote providers return only symbols they handled; the service fills the rest from the next provider.

## Frontend (`frontend/`)

React 19 + Vite + TypeScript, TanStack Query for fetching, Zustand for workspace state,
lightweight-charts for price charts. See `frontend/src/panels/README.md` for the panel contract.
Design system: `frontend/src/styles/tokens.css` — use tokens, never raw hex in components.
