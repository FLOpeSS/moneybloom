import { useCrypto } from '../api/client'
import type { CryptoAsset } from '../api/types'
import { Sparkline } from '../components/Controls'
import { DataTable, type Column } from '../components/DataTable'
import { Change } from '../components/Num'
import { Empty, QueryView } from '../components/States'
import { fmtCompact, fmtPrice } from '../lib/format'
import type { PanelProps } from './registry'

export default function CryptoPanel({ setSymbol, width }: PanelProps) {
  const query = useCrypto(50)

  const columns: Column<CryptoAsset>[] = [
    { key: 'rank', header: '#', align: 'right', sort: (r) => r.rank, cell: (r) => <span className="num muted">{r.rank}</span> },
    {
      key: 'coin', header: 'Coin', sort: (r) => r.symbol,
      cell: (r) => (
        <>
          <span className="cry-sym">{r.symbol.toUpperCase()}</span>
          <span className="cry-name">{r.name}</span>
        </>
      ),
    },
    { key: 'price', header: 'Price', align: 'right', sort: (r) => r.price, cell: (r) => <span className="num">{fmtPrice(r.price)}</span> },
    { key: 'chg', header: '24h %', align: 'right', sort: (r) => r.changePct, cell: (r) => <Change value={r.changePct} pct /> },
    { key: 'spark', header: '7d', align: 'right', minPanelWidth: 680, cell: (r) => (r.sparkline && r.sparkline.length >= 2 ? <Sparkline values={r.sparkline} /> : <span className="spark-empty" />) },
    { key: 'mcap', header: 'Market cap', align: 'right', sort: (r) => r.marketCap, minPanelWidth: 440, cell: (r) => <span className="num muted">{fmtCompact(r.marketCap)}</span> },
    { key: 'volume', header: 'Volume', align: 'right', sort: (r) => r.volume, minPanelWidth: 780, cell: (r) => <span className="num muted">{fmtCompact(r.volume)}</span> },
  ]

  return (
    <div className="panel-col">
      <QueryView query={query} isEmpty={(d) => !d.length} empty={<Empty title="No crypto data" hint="The market data source may be unavailable" />}>
        {(d) => (
          <div className="panel-scroll">
            <DataTable
              rows={d}
              columns={columns}
              rowKey={(r) => r.id}
              initialSort={{ key: 'rank' }}
              onActivate={(r) => setSymbol(`${r.symbol.toUpperCase()}-USD`)}
              label="Cryptocurrencies by market cap"
              width={width}
            />
          </div>
        )}
      </QueryView>
    </div>
  )
}
