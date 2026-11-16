import { useState, type KeyboardEvent } from 'react'
import { useCurrencies, useFX } from '../api/client'
import type { FXRates } from '../api/types'
import { Segmented, Toolbar } from '../components/Controls'
import { DataTable, type Column } from '../components/DataTable'
import { Change } from '../components/Num'
import { Empty, QueryView } from '../components/States'
import { fmtDate, fmtNum } from '../lib/format'
import type { PanelProps } from './registry'

const QUICK_BASES = ['USD', 'EUR', 'GBP', 'JPY', 'BRL'] as const
const MAJORS = ['EUR', 'USD', 'GBP', 'JPY', 'CHF', 'CAD', 'AUD', 'CNY', 'BRL', 'MXN', 'INR', 'KRW']
const MATRIX = ['USD', 'EUR', 'GBP', 'JPY', 'CHF', 'BRL']

interface FXRow { code: string; name: string; rate: number; changePct?: number }

function fmtRate(v: number | null | undefined): string {
  if (v == null || !isFinite(v)) return '—'
  const a = Math.abs(v)
  if (a >= 100) return fmtNum(v, 2)
  if (a >= 1) return fmtNum(v, 4)
  return fmtNum(v, 6)
}

export default function FXPanel({ panel, setParams, setSymbol, open, width }: PanelProps) {
  const base = (panel.params.base as string) ?? 'USD'
  const [filter, setFilter] = useState('')
  const query = useFX(base)
  const currencies = useCurrencies()
  const nameMap = new Map((currencies.data ?? []).map((c) => [c.code, c.name]))

  const q = filter.trim().toLowerCase()

  const onRowKey = (e: KeyboardEvent<HTMLDivElement>) => {
    if (e.key !== 'Enter' || !e.shiftKey) return
    const tr = (e.target as HTMLElement).closest?.('tr')
    const code = tr?.querySelector<HTMLElement>('[data-code]')?.dataset.code
    if (!code) return
    e.preventDefault()
    e.stopPropagation()
    open('GP', `${base}-${code}`, { newPanel: true })
  }

  const chartBtn = (code: string) => (
    <button
      type="button"
      className="fxx-chart"
      tabIndex={-1}
      data-code={code}
      aria-label={`Chart ${base}/${code}`}
      title={`Chart ${base}/${code}`}
      onClick={(e) => { e.stopPropagation(); open('GP', `${base}-${code}`, { newPanel: true }) }}
    >
      <svg width="12" height="12" viewBox="0 0 12 12" aria-hidden>
        <path d="M1 10 L4 6 L7 8 L11 2" fill="none" stroke="currentColor" strokeWidth="1.25" />
      </svg>
    </button>
  )

  return (
    <div className="panel-col">
      <Toolbar>
        <Segmented
          label="Quick base"
          value={base}
          options={QUICK_BASES.map((b) => ({ value: b, label: b }))}
          onChange={(b) => setParams({ base: b })}
        />
        <select
          className="fxx-select"
          aria-label="Base currency"
          value={base}
          onChange={(e) => setParams({ base: e.target.value })}
        >
          {(currencies.data ?? []).map((c) => <option key={c.code} value={c.code}>{c.code} — {c.name}</option>)}
        </select>
        <input
          type="search"
          className="fxx-search"
          placeholder="Filter code or name"
          aria-label="Filter currencies"
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
        />
        <span className="toolbar-spacer" />
        {query.data?.date && <span className="muted">As of {fmtDate(query.data.date)}</span>}
      </Toolbar>
      <QueryView
        query={query}
        isEmpty={(d) => !d.rates || !Object.keys(d.rates).length}
        empty={<Empty title="No FX rates" hint="The rate source may be unavailable" />}
      >
        {(d) => {
          const codes = Object.keys(d.rates).filter((c) => c !== base)
          const major = MAJORS.filter((c) => codes.includes(c))
          const rest = codes.filter((c) => !MAJORS.includes(c)).sort()
          const rows: FXRow[] = [...major, ...rest]
            .filter((c) => !q || c.toLowerCase().includes(q) || (nameMap.get(c) ?? c).toLowerCase().includes(q))
            .map((code) => {
              const r = d.rates[code]
              const prev = d.prev?.[code]
              const changePct = prev ? ((r - prev) / prev) * 100 : undefined
              return { code, name: nameMap.get(code) ?? code, rate: r, changePct }
            })

          const columns: Column<FXRow>[] = [
            {
              key: 'pair', header: 'Pair', sort: (r) => r.code,
              cell: (r) => (
                <span className="fxx-pair">
                  <span className="fxx-pair-sym">{base}/{r.code}</span>
                  {width >= 380 && <span className="fxx-pair-name">{r.name}</span>}
                </span>
              ),
            },
            { key: 'rate', header: 'Rate', align: 'right', sort: (r) => r.rate, cell: (r) => <span className="num">{fmtRate(r.rate)}</span> },
            { key: 'chg', header: 'Change %', align: 'right', sort: (r) => r.changePct, cell: (r) => <Change value={r.changePct} pct /> },
            { key: 'chart', header: '', width: '26px', cell: (r) => chartBtn(r.code) },
          ]

          return (
            <div className="panel-scroll">
              {width > 760 && <CrossMatrix base={base} d={d} onPick={(a, b) => setSymbol(`${a}-${b}`)} />}
              <div onKeyDownCapture={onRowKey}>
                <DataTable
                  key={base}
                  rows={rows}
                  columns={columns}
                  rowKey={(r) => r.code}
                  onActivate={(r) => setSymbol(`${base}-${r.code}`)}
                  label={`${base} exchange rates`}
                  width={width}
                />
              </div>
            </div>
          )
        }}
      </QueryView>
    </div>
  )
}

function CrossMatrix({ base, d, onPick }: { base: string; d: FXRates; onPick: (a: string, b: string) => void }) {
  const rate = (c: string) => (c === base ? 1 : d.rates[c])
  return (
    <div className="fxx-matrix">
      <div className="fxx-matrix-title muted">Cross rates — units of column per 1 row</div>
      <table className="dt" aria-label="Cross-rate matrix">
        <thead>
          <tr>
            <th />
            {MATRIX.map((c) => <th key={c} className="r">{c}</th>)}
          </tr>
        </thead>
        <tbody>
          {MATRIX.map((a) => (
            <tr key={a}>
              <td className="fxx-matrix-row">{a}</td>
              {MATRIX.map((b) => {
                const cross = a === b ? null : rate(b) / rate(a)
                return (
                  <td key={b} className="r">
                    {a === b ? (
                      <span className="muted">—</span>
                    ) : (
                      <button type="button" className="fxx-cell" onClick={() => onPick(a, b)} title={`${a}/${b}`}>
                        <span className="num">{fmtRate(cross)}</span>
                      </button>
                    )}
                  </td>
                )
              })}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}
