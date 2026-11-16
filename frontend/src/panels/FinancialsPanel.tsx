import { useFinancials } from '../api/client'
import type { Statement, StmtRow } from '../api/types'
import { Segmented, Toolbar } from '../components/Controls'
import { Change } from '../components/Num'
import { Empty, QueryView } from '../components/States'
import { fmtCompact, fmtNum } from '../lib/format'
import type { PanelProps } from './registry'

type Kind = Statement['kind']

const KIND_LABEL: Record<Kind, string> = {
  income: 'Income',
  balance: 'Balance sheet',
  cashflow: 'Cash flow',
  ratios: 'Ratios',
}

const PCT_RE = /margin|percent|growth|yield|rate|return/i
const isPct = (label: string) => PCT_RE.test(label)

function fmtValue(kind: Kind, label: string, v: number | null): string {
  if (v == null || !isFinite(v)) return '—'
  if (kind === 'ratios') return isPct(label) ? `${fmtNum(v, 2)}%` : fmtNum(v, 2)
  return fmtCompact(v)
}

const negClass = (v: number | null): string => (v != null && v < 0 ? 'down' : '')

function yoy(row: StmtRow): number | null {
  const a = row.values[0]
  const b = row.values[1]
  if (a == null || b == null || b === 0) return null
  return ((a - b) / Math.abs(b)) * 100
}

export default function FinancialsPanel({ panel, setParams, width }: PanelProps) {
  const symbol = panel.symbol
  const freq = (panel.params.freq as 'annual' | 'quarterly') ?? 'annual'
  const query = useFinancials(symbol, freq)
  const data = query.data
  const kinds = data?.statements.map((s) => s.kind) ?? []
  const raw = panel.params.stmt as Kind | undefined
  const stmtKind: Kind = raw && kinds.includes(raw) ? raw : kinds[0] ?? 'income'

  if (!symbol) return <Empty title="No security loaded" hint="Type a ticker such as AAPL and press Enter" />

  return (
    <div className="panel-col">
      <Toolbar>
        <Segmented
          label="Frequency"
          value={freq}
          options={[
            { value: 'annual', label: 'Annual' },
            { value: 'quarterly', label: 'Quarterly' },
          ]}
          onChange={(f) => setParams({ freq: f })}
        />
        <span className="toolbar-spacer" />
        {kinds.length > 0 && (
          <Segmented
            label="Statement"
            value={stmtKind}
            options={kinds.map((k) => ({ value: k, label: KIND_LABEL[k] }))}
            onChange={(k) => setParams({ stmt: k })}
          />
        )}
      </Toolbar>
      <div className="panel-scroll">
        <QueryView
          query={query}
          isEmpty={(d) => !d.statements?.length || d.statements.every((s) => !s.rows?.length)}
          empty={<Empty title={`No financials for ${symbol}`} hint="Try another frequency" />}
        >
          {(d) => {
            const statement = d.statements.find((s) => s.kind === stmtKind) ?? d.statements[0]
            const kind = statement.kind
            const periods = statement.periods ?? []
            const showYoy = width > 640 && periods.length >= 2
            const yoyLabel = freq === 'annual' ? 'YoY' : 'QoQ'
            return (
              <table className="dt fa-table" aria-label={`${KIND_LABEL[kind]} ${freq} for ${symbol}`}>
                <thead>
                  <tr>
                    <th className="fa-label">Metric</th>
                    <th className="r">{periods[0]}</th>
                    {showYoy && <th className="r">{yoyLabel}</th>}
                    {periods.slice(1).map((p, i) => (
                      <th key={`${p}-${i}`} className="r">{p}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {statement.rows.map((row) => (
                    <tr key={row.label}>
                      <td className="fa-label" title={row.label}>{row.label}</td>
                      <td className={`r num ${negClass(row.values[0])}`}>{fmtValue(kind, row.label, row.values[0])}</td>
                      {showYoy && (
                        <td className="r num"><Change value={yoy(row)} pct /></td>
                      )}
                      {row.values.slice(1).map((v, i) => (
                        <td key={i} className={`r num ${negClass(v)}`}>{fmtValue(kind, row.label, v)}</td>
                      ))}
                    </tr>
                  ))}
                </tbody>
              </table>
            )
          }}
        </QueryView>
      </div>
    </div>
  )
}
