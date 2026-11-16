import { useEffect, useRef, useState } from 'react'
import { useYieldCurve } from '../api/client'
import type { CurvePoint } from '../api/types'
import { Empty, QueryView } from '../components/States'
import { fmtDate, fmtNum } from '../lib/format'
import type { PanelProps } from './registry'

const PAD_L = 44
const PAD_R = 10
const PAD_T = 12
const PAD_B = 22

export default function YieldCurvePanel({ width }: PanelProps) {
  const query = useYieldCurve()

  return (
    <div className="panel-col">
      <QueryView
        query={query}
        isEmpty={(d) => !d.points?.length}
        loadingLabel="Loading yield curve"
        empty={<Empty title="No yield curve data" hint="The Treasury data source may be unavailable" />}
      >
        {(d) => <CurveBody points={d.points} date={d.date} width={width} />}
      </QueryView>
    </div>
  )
}

function CurveBody({ points, date, width }: { points: CurvePoint[]; date: string; width: number }) {
  const hostRef = useRef<HTMLDivElement>(null)
  const [h, setH] = useState(240)

  useEffect(() => {
    const el = hostRef.current
    if (!el) return
    const ro = new ResizeObserver((entries) => {
      const rect = entries[0]?.contentRect
      if (rect && rect.height > 0) setH(rect.height)
    })
    ro.observe(el)
    return () => ro.disconnect()
  }, [])

  const ys = points.map((p) => p.yield)
  const min = Math.min(...ys)
  const max = Math.max(...ys)
  const range = max - min || 1
  const yMin = min - range * 0.1
  const yMax = max + range * 0.1

  const cw = Math.max(width - PAD_L - PAD_R, 60)
  const ch = Math.max(h - PAD_T - PAD_B, 60)
  const maxMonths = Math.max(...points.map((p) => p.months), 1)

  const x = (m: number) => PAD_L + (Math.log(m + 1) / Math.log(maxMonths + 1)) * cw
  const y = (v: number) => PAD_T + (1 - (v - yMin) / (yMax - yMin)) * ch

  const line = points.map((p) => `${x(p.months).toFixed(1)},${y(p.yield).toFixed(1)}`).join(' ')

  const gridValues = Array.from({ length: 4 }, (_, i) => yMin + (i * (yMax - yMin)) / 3)

  const p2 = points.find((p) => p.months === 24) ?? points.find((p) => p.tenor === '2Y')
  const p10 = points.find((p) => p.months === 120) ?? points.find((p) => p.tenor === '10Y')
  let note: string | null = null
  let inverted = false
  if (p2 && p10) {
    const bp = Math.round(Math.abs(p10.yield - p2.yield) * 100)
    inverted = p2.yield > p10.yield
    note = inverted ? `Inverted: 2Y above 10Y by ${bp} bp` : `Normal: 10Y above 2Y by ${bp} bp`
  }

  const labelEvery = width < 440 ? 2 : 1

  return (
    <>
      <div className="yc-head">
        {note && <span className={inverted ? 'down' : 'muted'}>{note}</span>}
        <span className="yc-date muted">{fmtDate(date)}</span>
      </div>
      <div className="panel-fill yc-plot" ref={hostRef}>
        <svg width={width || 320} height={h} role="img" aria-label="US Treasury yield curve">
          {gridValues.map((gv, i) => (
            <g key={i}>
              <line x1={PAD_L} y1={y(gv)} x2={PAD_L + cw} y2={y(gv)} className="yc-grid" />
              <text x={PAD_L - 6} y={y(gv) + 3} className="yc-gridlabel" textAnchor="end">{fmtNum(gv, 2)}%</text>
            </g>
          ))}
          <polyline points={line} className="yc-line" fill="none" />
          {points.map((p, i) => (
            <g key={p.tenor}>
              <circle cx={x(p.months)} cy={y(p.yield)} r={2.5} className="yc-dot" />
              {(i % labelEvery === 0 || i === points.length - 1) && (
                <text x={x(p.months)} y={PAD_T + ch + 16} className="yc-xlabel" textAnchor="middle">{p.tenor}</text>
              )}
            </g>
          ))}
        </svg>
      </div>
      <div className="panel-scroll yc-table-wrap">
        <table className="dt" aria-label="Treasury yields by tenor">
          <thead>
            <tr>
              <th>Tenor</th>
              <th className="r">Yield</th>
            </tr>
          </thead>
          <tbody>
            {points.map((p) => (
              <tr key={p.tenor}>
                <td className="yc-tenor">{p.tenor}</td>
                <td className="r num">{fmtNum(p.yield, 2)}%</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </>
  )
}
