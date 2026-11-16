# MoneyBloom

A fast, keyboard-first market terminal and country-intelligence (OSINT) tool. A single Go binary serves the API, a live quote
stream and the web UI. Data comes from free sources, and every API key is optional.

```
› AAPL GP        price chart          › N            market news
› MSFT FA        financial statements › ECO          macro series (FRED)
› NVDA DES       company profile      › YC           Treasury yield curve
› TSLA FIL       SEC filings          › CRY / FX     crypto / currencies
› BTC-USD GP     crypto chart         › MOV / EVT    movers / earnings calendar
› USD-BRL GP     any currency pair    › WE           world economies table
› brazil         country economy      › CTRY         one country: GDP, inflation, policy rate…
›                                     › MAP          world map — click a country for its economy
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
Nasdaq, CoinGecko, FRED CSV, US Treasury, Frankfurter/ECB, currency-api (150+ currencies),
World Bank (country economies), BIS (central-bank policy rates) and Yahoo as a fallback.

| Key | Unlocks |
|---|---|
| `SEC_USER_AGENT="MoneyBloom you@example.com"` | SEC EDGAR filings (FIL); SEC requires a contact address |
| `FINNHUB_API_KEY` | faster quotes, company news, earnings calendar |
| `FRED_API_KEY` | FRED JSON API (the keyless CSV works too) |
| `ALPHAVANTAGE_API_KEY` | last-resort chart/quote fallback |

## World map & country dossiers

Open **World map** in the top bar (or go to `/map`, or type `map`). Countries are shaded by
travel risk (US State Dept advisory level) or by any indicator — growth, inflation, policy rate,
life expectancy, internet use, military spending, homicide rate… Click a country to open its
**dossier** beside the map; the URL follows (`/map/BR?ind=inflation`), so views are shareable
and Back works.

| Dossier tab | What it shows | Sources |
|---|---|---|
| Overview | flag, Wikipedia summary, head of state/government, government type, capital, population, area, languages, currency, calling code, internet domain, driving side, time zones, neighbours (clickable), memberships (UN, EU, NATO, G20…) | Wikidata, Wikipedia |
| Situation | travel advisory level, active disasters (GDACS), M4.5+ earthquakes (30 days), news (7 days) | US State Dept, GDACS, USGS, Google News |
| People | population, density, life expectancy, urbanisation, internet, electricity, inequality | World Bank |
| Security | military spending, armed forces, homicide rate | World Bank |
| Economy | GDP, growth, inflation, policy rate, debt, current account… plus currency and country ETF | World Bank, BIS, FX |

The map also has a **live events** overlay (toggle, 24 h / 7 d / 30 d, per-kind filters): conflict &
protest signals (GDELT, machine-coded from news — always marked *unverified*), earthquakes (USGS),
disasters (GDACS), storms/wildfires/volcanoes (NASA EONET), internet outages (IODA) and disease
outbreaks (WHO). Extra layers: sanctions exposure (OFAC), democracy, press freedom, corruption,
political regime, human development.

The dossier adds a **Politics** tab (legislature, ruling parties, last/next election, governance
indices), sanctions, conflict signals, outages, outbreaks and on-demand live air traffic (OpenSky) on
**Situation**, local-language news, **Notes** (saved in your browser), Markdown / PDF export, and a
source + "updated N ago" line on every section.

Analyst tools: **Compare** (`/compare?c=BR,AR,MX`, up to 4 countries side by side), **Search**
(`/search?q=…` across sanctions, events, news and countries) and a **watchlist** with an alert inbox
(top-bar bell) that flags advisory changes, severe hazards, outages, outbreaks and conflict spikes.

All keyless. In the terminal, `brazil` or `BR CTRY` opens the same dossier as a panel; `compare BR AR`
and any free text ("Search everything for …") work from the command line.

Not included (need registration/keys): ACLED / UCDP verified conflict data, NASA FIRMS fire hotspots.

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
