import { useMovers } from '../api/client'
import type { Quote } from '../api/types'
import { Segmented, Toolbar } from '../components/Controls'
import { DataTable, type Column } from '../components/DataTable'
import { Change } from '../components/Num'
import { Empty, QueryView } from '../components/States'
import { fmtCompact, fmtPrice } from '../lib/format'
import type { PanelProps } from './registry'

type Tab = 'gainers' | 'losers' | 'mostActive'

const TABS: { value: Tab; label: string }[] = [
  { value: 'gainers', label: 'Gainers' },
  { value: 'losers', label: 'Losers' },
  { value: 'mostActive', label: 'Most active' },
]

export default function MoversPanel({ panel, setParams, setSymbol, width }: PanelProps) {
  const tab = (panel.params.tab as Tab) ?? 'gainers'
  const query = useMovers()
  const wide = width >= 380

  const columns: Column<Quote>[] = [
    {
      key: 'symbol', header: 'Symbol', sort: (r) => r.symbol,
      cell: (r) => (
        <>
          <span className="mov-sym">{r.symbol}</span>
          {wide && r.name && <span className="mov-name">{r.name}</span>}
        </>
      ),
    },
    { key: 'last', header: 'Last', align: 'right', sort: (r) => r.price, cell: (r) => <span className="num">{fmtPrice(r.price)}</span> },
    { key: 'chg', header: 'Chg %', align: 'right', sort: (r) => r.changePct, cell: (r) => <Change value={r.changePct} pct /> },
    { key: 'volume', header: 'Volume', align: 'right', sort: (r) => r.volume, minPanelWidth: 460, cell: (r) => <span className="num muted">{fmtCompact(r.volume)}</span> },
  ]

  const initialSort =
    tab === 'mostActive' ? { key: 'volume', desc: true } : { key: 'chg', desc: tab === 'gainers' }

  return (
    <div className="panel-col">
      <Toolbar>
        <Segmented label="Movers list" value={tab} options={TABS} onChange={(t) => setParams({ tab: t })} />
        <span className="toolbar-spacer" />
        {query.data?.asOf && <span className="muted">{query.data.asOf.replace(/^Data as of /i, 'As of ')}</span>}
      </Toolbar>
      <QueryView
        query={query}
        isEmpty={(d) => !d[tab]?.length}
        empty={<Empty title="No movers available" hint="The list may be empty while the market is closed" />}
      >
        {(d) => (
          <div className="panel-scroll">
            <DataTable
              key={tab}
              rows={d[tab]}
              columns={d[tab].some((r) => r.volume) ? columns : columns.filter((c) => c.key !== 'volume')}
              rowKey={(r) => r.symbol}
              initialSort={initialSort}
              onActivate={(r) => setSymbol(r.symbol)}
              label={`${tab} movers`}
              width={width}
            />
          </div>
        )}
      </QueryView>
    </div>
  )
}
