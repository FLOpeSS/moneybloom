import { useMemo } from 'react'
import { useMacro } from '../api/client'
import type { MacroPoint, MacroSeries } from '../api/types'
import { Segmented, Toolbar } from '../components/Controls'
import { Change } from '../components/Num'
import { Empty, QueryView } from '../components/States'
import { TimeChart } from '../components/TimeChart'
import { fmtDate, fmtNum } from '../lib/format'
import type { PanelProps } from './registry'

const SERIES: { id: string; label: string }[] = [
  { id: 'DGS10', label: '10-year Treasury yield' },
  { id: 'DGS2', label: '2-year Treasury yield' },
  { id: 'T10Y2Y', label: '10Y–2Y spread' },
  { id: 'FEDFUNDS', label: 'Fed funds rate' },
  { id: 'CPIAUCSL', label: 'Consumer prices (CPI)' },
  { id: 'UNRATE', label: 'Unemployment rate' },
  { id: 'PAYEMS', label: 'Nonfarm payrolls' },
  { id: 'GDP', label: 'Nominal GDP' },
  { id: 'M2SL', label: 'M2 money supply' },
  { id: 'VIXCLS', label: 'VIX' },
  { id: 'DCOILWTICO', label: 'WTI crude oil' },
  { id: 'MORTGAGE30US', label: '30-year mortgage rate' },
  { id: 'ICSA', label: 'Initial jobless claims' },
  { id: 'BAMLH0A0HYM2', label: 'High-yield spread' },
]

type Span = '1Y' | '5Y' | '10Y' | 'Max'

const SPANS: { value: Span; label: string; years?: number }[] = [
  { value: '1Y', label: '1Y', years: 1 },
  { value: '5Y', label: '5Y', years: 5 },
  { value: '10Y', label: '10Y', years: 10 },
  { value: 'Max', label: 'Max' },
]

const fmt2 = (v: number) => fmtNum(v, 2)

function localISO(d: Date): string {
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

function fromFor(span: Span): string {
  if (span === 'Max') return '1950-01-01'
  const years = SPANS.find((s) => s.value === span)?.years ?? 1
  const d = new Date()
  d.setFullYear(d.getFullYear() - years)
  return localISO(d)
}

function yearAgo(points: MacroPoint[], latest: MacroPoint): MacroPoint | undefined {
  const target = new Date(latest.date)
  target.setFullYear(target.getFullYear() - 1)
  const t = target.getTime()
  let best: MacroPoint | undefined
  let bestDiff = Infinity
  for (const p of points) {
    const diff = Math.abs(new Date(p.date).getTime() - t)
    if (diff < bestDiff) { bestDiff = diff; best = p }
  }
  return best
}

export default function MacroPanel({ panel, setParams }: PanelProps) {
  const seriesId = (panel.params.series as string) ?? 'DGS10'
  const span = (panel.params.span as Span) ?? '10Y'
  const from = fromFor(span)
  const query = useMacro(seriesId, from)

  const meta = SERIES.find((s) => s.id === seriesId)

  return (
    <div className="panel-col">
      <Toolbar>
        <select className="eco-select" aria-label="Series" value={seriesId} onChange={(e) => setParams({ series: e.target.value })}>
          {SERIES.map((s) => <option key={s.id} value={s.id}>{s.label}</option>)}
        </select>
        <span className="toolbar-spacer" />
        <Segmented label="Range" value={span} options={SPANS.map((s) => ({ value: s.value, label: s.label }))} onChange={(v) => setParams({ span: v })} />
      </Toolbar>
      <QueryView
        query={query}
        isEmpty={(d) => !d.points?.length}
        loadingLabel={`Loading ${meta?.label ?? seriesId}`}
        empty={<Empty title={`No data for ${seriesId}`} hint="This FRED series may not be available" />}
      >
        {(d) => <MacroBody d={d} seriesId={seriesId} />}
      </QueryView>
    </div>
  )
}

function MacroBody({ d, seriesId }: { d: MacroSeries; seriesId: string }) {
  const points = d.points
  const latest = points[points.length - 1]
  const prev = yearAgo(points, latest)
  const delta = prev ? latest.value - prev.value : undefined
  const chartPoints = useMemo(() => points.map((p) => ({ time: p.date, value: p.value })), [points])

  return (
    <>
      <div className="eco-head">
        <span className="eco-value">{fmtNum(latest.value, 2)}</span>
        {d.units && <span className="eco-units muted">{d.units}</span>}
        <span className="eco-date muted">{fmtDate(latest.date)}</span>
        <span className="eco-change">
          <Change value={delta} />
          {delta != null && <span className="muted">1y</span>}
        </span>
      </div>
      <div className="panel-fill">
        <TimeChart label={`${seriesId} ${d.title}`} points={chartPoints} kind="area" volume={false} format={fmt2} />
      </div>
    </>
  )
}
