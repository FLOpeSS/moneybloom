// Thin wrapper over TradingView lightweight-charts (canvas — stays fast with
// thousands of points). Colours come from CSS tokens and follow theme changes.
import {
  AreaSeries, CandlestickSeries, ColorType, createChart, CrosshairMode, HistogramSeries, LineSeries,
  LineStyle, type IChartApi, type ISeriesApi, type SeriesType, type Time, type UTCTimestamp,
} from 'lightweight-charts'
import { useEffect, useRef, useState } from 'react'
import type { Candle } from '../api/types'
import { fmtCompact, fmtDate, fmtPrice } from '../lib/format'

export type ChartKind = 'area' | 'candles' | 'line'

export interface LinePoint {
  time: number | string // unix seconds, or 'YYYY-MM-DD'
  value: number
}

interface Props {
  candles?: Candle[]
  points?: LinePoint[]
  kind?: ChartKind
  volume?: boolean
  /** draws a dashed reference line (e.g. previous close) */
  baseline?: number
  /** show time-of-day on the axis */
  intraday?: boolean
  /** value formatter for crosshair legend & axis */
  format?: (v: number) => string
  label: string
}

function tokens() {
  const s = getComputedStyle(document.documentElement)
  const v = (n: string) => s.getPropertyValue(n).trim()
  return {
    text: v('--text-3'), grid: v('--chart-grid'), line: v('--chart-line'),
    areaTop: v('--chart-area-top'), areaBottom: v('--chart-area-bottom'),
    up: v('--up'), down: v('--down'), volume: v('--chart-volume'), rule: v('--rule'),
    cmd: v('--cmd'), font: v('--font-ui'),
  }
}

/** Re-render key that changes when the colour theme flips. */
function useThemeKey() {
  const [k, setK] = useState(0)
  useEffect(() => {
    const mq = window.matchMedia('(prefers-color-scheme: dark)')
    const bump = () => setK((x) => x + 1)
    mq.addEventListener('change', bump)
    const mo = new MutationObserver(bump)
    mo.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] })
    return () => { mq.removeEventListener('change', bump); mo.disconnect() }
  }, [])
  return k
}

export function TimeChart({ candles, points, kind = 'area', volume = true, baseline, intraday, format = fmtPrice, label }: Props) {
  const host = useRef<HTMLDivElement>(null)
  const chartRef = useRef<IChartApi | null>(null)
  const [legend, setLegend] = useState<{ t: string; v: string; o?: string; h?: string; l?: string; vol?: string } | null>(null)
  const themeKey = useThemeKey()

  useEffect(() => {
    if (!host.current) return
    const t = tokens()
    const chart = createChart(host.current, {
      autoSize: true,
      layout: {
        background: { type: ColorType.Solid, color: 'transparent' },
        textColor: t.text, fontFamily: t.font, fontSize: 11, attributionLogo: false,
      },
      grid: { vertLines: { visible: false }, horzLines: { color: t.grid } },
      rightPriceScale: { borderVisible: false, scaleMargins: { top: 0.08, bottom: volume ? 0.22 : 0.06 } },
      timeScale: { borderVisible: false, timeVisible: !!intraday, secondsVisible: false, rightOffset: 2 },
      crosshair: {
        mode: CrosshairMode.Magnet,
        vertLine: { color: t.rule, labelBackgroundColor: t.cmd, style: LineStyle.Solid, width: 1 },
        horzLine: { color: t.rule, labelBackgroundColor: t.cmd, style: LineStyle.Dashed },
      },
      localization: { priceFormatter: format },
      handleScale: { axisPressedMouseMove: true },
    })
    chartRef.current = chart

    let main: ISeriesApi<SeriesType>
    const toTime = (x: number | string) => (typeof x === 'number' ? (x as UTCTimestamp) : (x as Time))

    if (candles && candles.length) {
      if (kind === 'candles') {
        main = chart.addSeries(CandlestickSeries, {
          upColor: t.up, downColor: t.down, borderUpColor: t.up, borderDownColor: t.down,
          wickUpColor: t.up, wickDownColor: t.down, priceLineVisible: false,
        })
        main.setData(candles.map((c) => ({ time: c.t as UTCTimestamp, open: c.o, high: c.h, low: c.l, close: c.c })))
      } else {
        const series = kind === 'line'
          ? chart.addSeries(LineSeries, { color: t.line, lineWidth: 2, priceLineVisible: false })
          : chart.addSeries(AreaSeries, { lineColor: t.line, topColor: t.areaTop, bottomColor: t.areaBottom, lineWidth: 2, priceLineVisible: false })
        series.setData(candles.map((c) => ({ time: c.t as UTCTimestamp, value: c.c })))
        main = series
      }
      if (volume && candles.some((c) => c.v)) {
        const vol = chart.addSeries(HistogramSeries, { priceScaleId: 'vol', priceFormat: { type: 'volume' }, lastValueVisible: false, priceLineVisible: false })
        chart.priceScale('vol').applyOptions({ scaleMargins: { top: 0.82, bottom: 0 } })
        vol.setData(candles.map((c, i) => ({
          time: c.t as UTCTimestamp, value: c.v ?? 0,
          color: (i && c.c < candles[i - 1].c ? t.down : t.up) + '66',
        })))
      }
    } else {
      main = kind === 'line'
        ? chart.addSeries(LineSeries, { color: t.line, lineWidth: 2, priceLineVisible: false })
        : chart.addSeries(AreaSeries, { lineColor: t.line, topColor: t.areaTop, bottomColor: t.areaBottom, lineWidth: 2, priceLineVisible: false })
      main.setData((points ?? []).map((p) => ({ time: toTime(p.time), value: p.value })))
    }

    if (baseline) {
      main.createPriceLine({ price: baseline, color: t.text, lineStyle: LineStyle.Dashed, lineWidth: 1, axisLabelVisible: true, title: 'prev' })
    }
    chart.timeScale().fitContent()

    const byTime = new Map<number, Candle>()
    candles?.forEach((c) => byTime.set(c.t, c))
    chart.subscribeCrosshairMove((p) => {
      if (!p.time || !p.seriesData.size) { setLegend(null); return }
      const d = p.seriesData.get(main) as { value?: number; close?: number } | undefined
      const tnum = typeof p.time === 'number' ? p.time : null
      const c = tnum != null ? byTime.get(tnum) : undefined
      const when = tnum != null ? new Date(tnum * 1000) : new Date(String(p.time))
      setLegend({
        t: intraday ? when.toLocaleString('en-US', { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', hour12: false }) : fmtDate(when),
        v: format(d?.value ?? d?.close ?? NaN),
        o: c && kind === 'candles' ? format(c.o) : undefined,
        h: c && kind === 'candles' ? format(c.h) : undefined,
        l: c && kind === 'candles' ? format(c.l) : undefined,
        vol: c?.v ? fmtCompact(c.v) : undefined,
      })
    })

    return () => { chart.remove(); chartRef.current = null }
  }, [candles, points, kind, volume, baseline, intraday, format, themeKey])

  return (
    <div className="tchart" role="img" aria-label={label}>
      <div ref={host} className="tchart-host" />
      {legend && (
        <div className="tchart-legend" aria-hidden>
          <span>{legend.t}</span>
          {legend.o && <span>O {legend.o}</span>}
          {legend.h && <span>H {legend.h}</span>}
          {legend.l && <span>L {legend.l}</span>}
          <span className="tchart-legend-v">{legend.o ? 'C ' : ''}{legend.v}</span>
          {legend.vol && <span>Vol {legend.vol}</span>}
        </div>
      )}
    </div>
  )
}
