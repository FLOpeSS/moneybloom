import { useEarnings } from '../api/client'
import type { EarningsEvent } from '../api/types'
import { Toolbar } from '../components/Controls'
import { DataTable, type Column } from '../components/DataTable'
import { Empty, QueryView } from '../components/States'
import { fmtCompact, fmtNum } from '../lib/format'
import type { PanelProps } from './registry'

function localISO(d: Date): string {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

function shiftWeekday(d: Date, dir: 1 | -1): Date {
  const out = new Date(d)
  do { out.setDate(out.getDate() + dir) } while (out.getDay() === 0 || out.getDay() === 6)
  return out
}

export default function EarningsPanel({ panel, setParams, setSymbol, width }: PanelProps) {
  const date = (panel.params.date as string) ?? localISO(new Date())
  const query = useEarnings(date)
  const d = new Date(`${date}T00:00:00`)
  const label = d.toLocaleDateString('en-US', { weekday: 'short', month: 'short', day: 'numeric' })

  const columns: Column<EarningsEvent>[] = [
    { key: 'time', header: 'Time', sort: (r) => (r.time === 'pre' ? 0 : r.time === 'post' ? 1 : 2), cell: (r) => <span className="muted">{r.time === 'pre' ? 'Before open' : r.time === 'post' ? 'After close' : '—'}</span> },
    { key: 'symbol', header: 'Symbol', sort: (r) => r.symbol, cell: (r) => <span className="evt-sym">{r.symbol}</span> },
    { key: 'company', header: 'Company', sort: (r) => r.name, minPanelWidth: 420, cell: (r) => <span className="muted">{r.name}</span> },
    { key: 'eps', header: 'EPS est.', align: 'right', sort: (r) => r.epsForecast, minPanelWidth: 520, cell: (r) => <span className="num">{fmtNum(r.epsForecast)}</span> },
    { key: 'mcap', header: 'Market cap', align: 'right', sort: (r) => r.marketCap, cell: (r) => <span className="num muted">{fmtCompact(r.marketCap)}</span> },
  ]

  return (
    <div className="panel-col">
      <Toolbar>
        <div className="evt-nav">
          <button className="btn" aria-label="Previous day" onClick={() => setParams({ date: localISO(shiftWeekday(d, -1)) })}>‹</button>
          <span className="evt-date">{label}</span>
          <button className="btn" aria-label="Next day" onClick={() => setParams({ date: localISO(shiftWeekday(d, 1)) })}>›</button>
        </div>
        <button className="btn" onClick={() => setParams({ date: localISO(new Date()) })}>Today</button>
      </Toolbar>
      <QueryView query={query} isEmpty={(arr) => !arr.length} empty={<Empty title="No earnings reports scheduled for this day" hint="Try the next trading day" />}>
        {(arr) => (
          <div className="panel-scroll">
            <DataTable
              rows={arr}
              columns={columns}
              rowKey={(r) => r.symbol}
              initialSort={{ key: 'mcap', desc: true }}
              onActivate={(r) => setSymbol(r.symbol)}
              label={`Earnings for ${label}`}
              width={width}
            />
          </div>
        )}
      </QueryView>
    </div>
  )
}
