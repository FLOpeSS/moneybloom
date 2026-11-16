import { useEffect, useMemo } from 'react'
import { useQuotes } from '../api/client'
import { ingest, useLiveQuote, useLiveSymbols } from '../api/live'
import { useBloom } from '../components/Num'
import { Empty } from '../components/States'
import { dir, fmtCompact, fmtPct, fmtPrice, fmtChange } from '../lib/format'
import { useWorkspace } from '../state/workspace'
import type { PanelProps } from './registry'

export default function WatchlistPanel({ panel, setSymbol, width }: PanelProps) {
  const lists = useWorkspace((s) => s.watchlists)
  const active = useWorkspace((s) => s.activeWatchlist)
  const setActive = useWorkspace((s) => s.setActiveWatchlist)
  const remove = useWorkspace((s) => s.removeFromWatchlist)
  const move = useWorkspace((s) => s.moveInWatchlist)
  const list = lists[active] ?? lists[0]
  const symbols = useMemo(() => list?.symbols ?? [], [list])

  // Initial snapshot via REST (fast, cached server-side), then live via SSE.
  const snap = useQuotes(symbols, { refetchInterval: 30_000 })
  useEffect(() => { if (snap.data) ingest(snap.data) }, [snap.data])
  useLiveSymbols(symbols)

  const wide = width > 420
  const wider = width > 560

  if (!list) return <Empty title="No watchlist" />

  return (
    <div className="panel-col">
      {lists.length > 1 && (
        <div className="toolbar">
          <div className="seg" role="tablist" aria-label="Watchlists">
            {lists.map((w, i) => (
              <button key={w.name} role="tab" aria-selected={i === active} className={i === active ? 'on' : undefined} onClick={() => setActive(i)}>
                {w.name}
              </button>
            ))}
          </div>
        </div>
      )}
      {symbols.length === 0 ? (
        <Empty title="This watchlist is empty" hint={<>Type a ticker, then <kbd>+</kbd> to add it from the command menu</>} />
      ) : (
        <div className="panel-scroll">
          <table className="dt wl" aria-label={`Watchlist ${list.name}`}>
            <thead>
              <tr>
                <th>Symbol</th>
                <th className="r">Last</th>
                <th className="r">Chg</th>
                <th className="r">Chg %</th>
                {wide && <th className="r">Volume</th>}
                {wider && <th className="r">Range</th>}
              </tr>
            </thead>
            <tbody
              onKeyDown={(e) => {
                const tr = (e.target as HTMLElement).closest('tr')
                const sym = tr?.dataset.symbol
                if (!sym) return
                if (e.key === 'ArrowDown') { e.preventDefault(); (tr!.nextElementSibling as HTMLElement | null)?.focus() }
                else if (e.key === 'ArrowUp') { e.preventDefault(); (tr!.previousElementSibling as HTMLElement | null)?.focus() }
                else if (e.key === 'Enter') { e.preventDefault(); setSymbol(sym) }
                else if (e.key === 'Delete' || e.key === 'Backspace') { e.preventDefault(); remove(sym) }
                else if (e.altKey && e.key === 'ArrowUp') move(sym, -1)
                else if (e.altKey && e.key === 'ArrowDown') move(sym, 1)
              }}
            >
              {symbols.map((s) => (
                <Row key={s} symbol={s} selected={panel.symbol === s} wide={wide} wider={wider} onPick={() => setSymbol(s)} />
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}

function Row({ symbol, selected, wide, wider, onPick }: { symbol: string; selected: boolean; wide: boolean; wider: boolean; onPick: () => void }) {
  const q = useLiveQuote(symbol)
  const bloom = useBloom<HTMLTableCellElement>(q?.seq, q?.tick)
  const d = dir(q?.change)
  const lo = q?.low
  const hi = q?.high
  const pos = q && lo != null && hi != null && hi > lo ? ((q.price - lo) / (hi - lo)) * 100 : null
  return (
    <tr data-symbol={symbol} tabIndex={0} className={selected ? 'selected' : undefined} aria-selected={selected || undefined} onClick={onPick}>
      <td>
        <span className="wl-sym">{symbol}</span>
        {wide && q?.name && <span className="wl-name">{q.name}</span>}
      </td>
      <td ref={bloom} className="r num bloom">{fmtPrice(q?.price)}</td>
      <td className={`r num ${d}`}>{fmtChange(q?.change)}</td>
      <td className={`r num ${d}`}>{fmtPct(q?.changePct)}</td>
      {wide && <td className="r num muted">{fmtCompact(q?.volume)}</td>}
      {wider && (
        <td className="r">
          {pos != null ? (
            <span className="dayrange" title={`Day range ${fmtPrice(lo)} – ${fmtPrice(hi)}`}>
              <span className="dayrange-dot" style={{ left: `${pos}%` }} />
            </span>
          ) : <span className="muted">—</span>}
        </td>
      )}
    </tr>
  )
}
