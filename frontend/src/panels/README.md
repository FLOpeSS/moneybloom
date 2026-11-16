# Panel contract

A panel is one MoneyBloom "function" (GP, DES, N …) rendered inside a tiled frame.
The frame (header, link dot, maximise/close, error boundary, Suspense) is provided —
a panel renders only its body.

```tsx
import type { PanelProps } from './registry'
export default function FooPanel({ panel, focused, width, setSymbol, setParams, open }: PanelProps) { … }
```

- `panel.symbol` — the loaded security (may be `null`; show an `<Empty>` hint then).
- `panel.params` — persisted panel-local state (selected tab, range, series id…). Read with a default:
  `const freq = (panel.params.freq as 'annual' | 'quarterly') ?? 'annual'`; write with `setParams({ freq })`.
- `width` — body width in px. Hide secondary columns in narrow panels (`Column.minPanelWidth`).
- `setSymbol(sym)` — load a security here; propagates to the panel's link group (so picking a row in
  Movers updates every linked chart). Use for row activation in market-wide lists.
- `open(fn, symbol, { newPanel })` — open another function, e.g. `open('GP', 'AAPL', { newPanel: true })`.

## Building blocks (use these — do not re-invent)

| Import | Use |
|---|---|
| `../api/client` | data hooks: `useProfile`, `useNews`, `useFinancials`, `useFilings`, `useMovers`, `useCrypto`, `useCryptoChart`, `useFX`, `useMacro`, `useYieldCurve`, `useEarnings`, `useQuotes` |
| `../api/types` | wire types |
| `../components/States` | `<QueryView query={q} isEmpty={…} empty={…}>{data => …}</QueryView>` handles loading / error / empty. Also `<Empty>`, `<Loading>`, `<ErrorState>` |
| `../components/DataTable` | sortable, keyboard-navigable table (`columns`, `rows`, `rowKey`, `onActivate`, `width`) |
| `../components/Controls` | `<Toolbar>` (row under the header for panel controls), `<Segmented>` (tabs/radio), `<Sparkline>` |
| `../components/Num` | `<Change value pct?>` coloured signed change; `<LivePrice symbol>` live price with bloom |
| `../components/TimeChart` | canvas time-series chart: `candles` or `points` (`{time: 'YYYY-MM-DD' | unixSec, value}`), `kind`, `format` |
| `../lib/format` | `fmtPrice`, `fmtNum`, `fmtChange`, `fmtPct`, `fmtCompact`, `fmtDate`, `fmtWhen`, `fmtAgo`, `dir` |

Layout primitives (classes in `../styles/app.css`): `.panel-col` (column flex container),
`.panel-scroll` (scrolling region), `.panel-fill` (fills remaining space; required parent for `TimeChart`),
`.toolbar`, `.toolbar-spacer`, `.num`, `.up`/`.down`/`.flat`, `.muted`, `.r` (right-align), `.dt` (table).

## Rules

1. Colours only via CSS variables from `../styles/tokens.css` (`var(--text-2)`, `var(--up)` …). No raw hex.
2. Put panel-specific CSS in the stylesheet your task names (`src/styles/panels-security.css` or `src/styles/panels-market.css`) under a class prefix unique to your panel
   (e.g. `.des-…`, `.news-…`). Do not edit `app.css` or `tokens.css`.
3. Numbers right-aligned with `.num` (tabular figures). Signs via `fmtChange`/`fmtPct` (true minus sign).
4. Every interactive element is a real `<button>`/`<a>` and keyboard reachable; tables use `DataTable`
   so ↑/↓/Enter work. External links: `target="_blank" rel="noreferrer"`.
5. Copy: sentence case, plain words, no exclamation marks. Empty states say what to do next
   ("No filings found for TSLA — EDGAR has no record of this ticker").
6. Panels must look right from ~280px wide up to full screen.
7. `npx tsc -b` must pass. No new npm dependencies.
