import { useFX } from '../api/client'
import { Segmented, Toolbar } from '../components/Controls'
import { DataTable, type Column } from '../components/DataTable'
import { Change } from '../components/Num'
import { Empty, QueryView } from '../components/States'
import { fmtDate, fmtNum } from '../lib/format'
import type { PanelProps } from './registry'

const BASES = ['USD', 'EUR', 'GBP', 'JPY'] as const

const CURRENCIES = ['EUR', 'USD', 'GBP', 'JPY', 'CHF', 'CAD', 'AUD', 'NZD', 'CNY', 'HKD', 'SGD', 'SEK', 'NOK', 'MXN', 'BRL', 'INR', 'KRW', 'ZAR']

const MAJORS = ['USD', 'EUR', 'GBP', 'JPY', 'CHF', 'CAD']

interface FXRow { ccy: string; rate: number; changePct?: number }

export default function FXPanel({ panel, setParams, width }: PanelProps) {
  const base = (panel.params.base as string) ?? 'USD'
  const query = useFX(base)

  const fmtRate = (v: number | null | undefined) => (v == null ? '—' : v >= 100 ? fmtNum(v, 2) : fmtNum(v, 4))

  const columns: Column<FXRow>[] = [
    { key: 'pair', header: 'Pair', sort: (r) => r.ccy, cell: (r) => <span className="fx-pair"><span className="fx-base">{base}</span><span className="fx-sep">/</span>{r.ccy}</span> },
    { key: 'rate', header: 'Rate', align: 'right', sort: (r) => r.rate, cell: (r) => <span className="num">{fmtRate(r.rate)}</span> },
    { key: 'chg', header: 'Change %', align: 'right', sort: (r) => r.changePct, cell: (r) => <Change value={r.changePct} pct /> },
  ]

  return (
    <div className="panel-col">
      <Toolbar>
        <Segmented label="Base currency" value={base} options={BASES.map((b) => ({ value: b, label: b }))} onChange={(b) => setParams({ base: b })} />
        <span className="toolbar-spacer" />
        {query.data?.date && <span className="muted">as of {fmtDate(query.data.date)}</span>}
      </Toolbar>
      <QueryView query={query} isEmpty={(d) => !d.rates} empty={<Empty title="No FX rates" hint="The rate source may be unavailable" />}>
        {(d) => {
          const rate = (c: string): number => (c === base ? 1 : d.rates[c])
          const rows: FXRow[] = CURRENCIES.filter((c) => c !== base).map((ccy) => {
            const r = rate(ccy)
            const prev = d.prev?.[ccy]
            const changePct = prev ? ((r - prev) / prev) * 100 : undefined
            return { ccy, rate: r, changePct }
          })
          return (
            <div className="panel-scroll">
              <DataTable rows={rows} columns={columns} rowKey={(r) => r.ccy} label="FX rates" width={width} />
              {width > 640 && (
                <div className="fx-matrix">
                  <div className="fx-matrix-title muted">Cross rates (units of column per 1 row)</div>
                  <table className="dt" aria-label="Cross-rate matrix">
                    <thead>
                      <tr>
                        <th />
                        {MAJORS.map((c) => <th key={c} className="r">{c}</th>)}
                      </tr>
                    </thead>
                    <tbody>
                      {MAJORS.map((a) => (
                        <tr key={a}>
                          <td className="fx-matrix-row">{a}</td>
                          {MAJORS.map((b) => {
                            const va = rate(a)
                            const vb = rate(b)
                            const cross = a === b ? null : vb / va
                            return <td key={b} className="r num">{a === b ? <span className="muted">—</span> : fmtRate(cross)}</td>
                          })}
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          )
        }}
      </QueryView>
    </div>
  )
}
