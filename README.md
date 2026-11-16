# MoneyBloom

A fast, keyboard-first market terminal. A single Go binary serves the API, a live quote
stream and the web UI. Data comes from free sources, and every API key is optional.

```
› AAPL GP        price chart          › N            market news
› MSFT FA        financial statements › ECO          macro series (FRED)
› NVDA DES       company profile      › YC           Treasury yield curve
› TSLA FIL       SEC filings          › CRY / FX     crypto / currencies
› BTC-USD GP     crypto chart         › MOV / EVT    movers / earnings calendar
```

## Run it

```bash
./mb run          # builds UI + binary, serves http://127.0.0.1:7777
./mb dev          # Go API on :7777 + Vite hot reload on http://localhost:5173
./mb test         # go vet + go test + TypeScript check
```

Go and Node live in `~/.local/opt/` (`./mb` adds them to `PATH`). For your own
shell, `~/.bashrc` has the export.

### Optional keys

Copy `backend/.env.example` to `backend/.env`. Without keys, the keyless sources still work:
Nasdaq, CoinGecko, FRED CSV, US Treasury, Frankfurter/ECB and Yahoo as a fallback.

| Key | Unlocks |
|---|---|
| `SEC_USER_AGENT="MoneyBloom you@example.com"` | SEC EDGAR filings (FIL); SEC requires a contact address |
| `FINNHUB_API_KEY` | faster quotes, company news, earnings calendar |
| `FRED_API_KEY` | FRED JSON API (the keyless CSV works too) |
| `ALPHAVANTAGE_API_KEY` | last-resort chart/quote fallback |

## Using it

- **Command line** (`Ctrl K`, `/`, or just start typing): a ticker, a function code, or both.
  `⏎` runs it in the focused panel, `⇧⏎` in a new panel, and `Tab` completes.
- **Panels**: `Tab` cycles focus, `Alt 1…9` jumps to a panel, `Ctrl ⏎` maximises, `Ctrl W` closes.
- **Linking**: the coloured dot on a panel is its link group. Panels that share a colour follow
  the same security. Click the dot, or press `Ctrl ⇧ L`, to change it.
- **Watchlist**: `↑ ↓` to move, `⏎` to load the symbol into linked panels, `Del` to remove,
  `Alt ↑/↓` to reorder. To add a symbol, type its ticker and choose "Add … to watchlist".
- Type `HELP` for everything.

## Why it's fast

- **Server cache with stale-while-revalidate**: repeat views are answered from memory, and
  refreshes happen in the background.
- **Request coalescing**: when 20 panels ask for the same thing, the server makes one upstream call.
- **One shared poller**: live quotes for every open tab come from a single batched upstream
  poll per tick, pushed over Server-Sent Events. Only changed quotes are sent.
- **Fallback chains with backoff**: if a source fails or rate-limits, the next one answers,
  and the throttled source gets an exponential cool-off.
- **Lean client**: canvas charts, per-symbol subscriptions (a tick re-renders one row),
  panels lazy-loaded per function, and fonts self-hosted.

See [ARCHITECTURE.md](ARCHITECTURE.md) for the internals.

## Data notes

Free data has limits. Nasdaq quotes are real-time for Nasdaq-listed names during market
hours, and some other quotes are delayed. FX is the ECB daily reference rate. This is a
research tool, not an execution venue.
