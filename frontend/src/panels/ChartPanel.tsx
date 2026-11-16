import { useChart } from '../api/client'
import { useLiveQuote, useLiveSymbols } from '../api/live'
import { RANGES, type Range } from '../api/types'
import { Segmented, Toolbar } from '../components/Controls'
import { Change, LivePrice } from '../components/Num'
import { Empty, QueryView } from '../components/States'
import { TimeChart, type ChartKind } from '../components/TimeChart'
import { fmtCompact, fmtPrice } from '../lib/format'
import type { PanelProps } from './registry'

const RANGE_LABEL: Record<Range, string> = { '1d': '1D', '5d': '5D', '1m': '1M', '6m': '6M', ytd: 'YTD', '1y': '1Y', '5y': '5Y', max: 'Max' }

export default function ChartPanel({ panel, setParams, width }: PanelProps) {
  const symbol = panel.symbol
  const range = (panel.params.range as Range) ?? '6m'
  const kind = (panel.params.kind as ChartKind) ?? 'area'
  const query = useChart(symbol, range)
  useLiveSymbols(symbol ? [symbol] : [])
  const live = useLiveQuote(symbol)

  if (!symbol) return <Empty title="No security loaded" hint="Type a ticker such as AAPL and press Enter" />

  const candles = query.data?.candles ?? []
  const first = candles[0]?.c
  const last = live?.price ?? candles[candles.length - 1]?.c
  // For 1D the reference is the previous close; for longer ranges, the first bar.
  const ref = range === '1d' ? (query.data?.prevClose ?? live?.prevClose ?? first) : first
  const rangeChg = last != null && ref ? last - ref : undefined
  const rangePct = rangeChg != null && ref ? (rangeChg / ref) * 100 : undefined

  return (
    <div className="panel-col">
      <div className="quote-head">
        <div className="quote-head-main">
          <span className="quote-price"><LivePrice symbol={symbol} fallback={last} /></span>
          <span className="quote-chg">
            <Change value={rangeChg} /> <Change value={rangePct} pct />
            <span className="muted"> {range === '1d' ? 'today' : RANGE_LABEL[range]}</span>
          </span>
        </div>
        {width > 520 && live && (
          <dl className="quote-stats">
            <div><dt>Open</dt><dd className="num">{fmtPrice(live.open)}</dd></div>
            <div><dt>High</dt><dd className="num">{fmtPrice(live.high)}</dd></div>
            <div><dt>Low</dt><dd className="num">{fmtPrice(live.low)}</dd></div>
            <div><dt>Volume</dt><dd className="num">{fmtCompact(live.volume)}</dd></div>
          </dl>
        )}
      </div>
      <Toolbar>
        <Segmented
          label="Range"
          value={range}
          options={RANGES.map((r) => ({ value: r, label: RANGE_LABEL[r] }))}
          onChange={(r) => setParams({ range: r })}
        />
        <span className="toolbar-spacer" />
        <Segmented
          label="Chart type"
          value={kind}
          options={[
            { value: 'area', label: 'Area' },
            { value: 'candles', label: 'Candles' },
            { value: 'line', label: 'Line' },
          ]}
          onChange={(k) => setParams({ kind: k })}
        />
      </Toolbar>
      <div className="panel-fill">
        <QueryView query={query} isEmpty={(d) => !d.candles?.length} loadingLabel={`Loading ${symbol}`}
          empty={<Empty title={`No price history for ${symbol}`} hint="Try another range" />}>
          {(d) => (
            <TimeChart
              label={`${symbol} price chart, ${RANGE_LABEL[range]}`}
              candles={d.candles}
              kind={range === '1d' && kind === 'candles' ? 'area' : kind}
              intraday={range === '1d' || range === '5d'}
              baseline={range === '1d' ? d.prevClose : undefined}
            />
          )}
        </QueryView>
      </div>
    </div>
  )
}
