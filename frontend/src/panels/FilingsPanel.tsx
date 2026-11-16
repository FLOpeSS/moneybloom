import { useFilings } from '../api/client'
import type { Filing } from '../api/types'
import { DataTable, type Column } from '../components/DataTable'
import { Segmented, Toolbar } from '../components/Controls'
import { Empty, QueryView } from '../components/States'
import { fmtDate } from '../lib/format'
import type { PanelProps } from './registry'

const FORM_OPTIONS = ['All', '10-K', '10-Q', '8-K', 'Other'] as const
type FormFilter = (typeof FORM_OPTIONS)[number]
const KNOWN = ['10-K', '10-Q', '8-K']

const matches = (f: Filing, form: string) => {
  if (form === 'All') return true
  if (form === 'Other') return !KNOWN.some((k) => f.form.startsWith(k))
  return f.form.startsWith(form)
}

const COLUMNS: Column<Filing>[] = [
  { key: 'filed', header: 'Filed', width: 100, sort: (f) => f.filed, cell: (f) => <span className="num">{fmtDate(f.filed)}</span> },
  { key: 'form', header: 'Form', width: 64, sort: (f) => f.form, cell: (f) => <span className="fil-tag">{f.form}</span> },
  { key: 'desc', header: 'Description', minPanelWidth: 420, cell: (f) => <span className="fil-desc" title={f.description}>{f.description || '—'}</span> },
  { key: 'period', header: 'Period', align: 'right', width: 100, minPanelWidth: 560, sort: (f) => f.reportDate ?? '', cell: (f) => <span className="num muted">{fmtDate(f.reportDate)}</span> },
]

export default function FilingsPanel({ panel, setParams, width }: PanelProps) {
  const symbol = panel.symbol
  const query = useFilings(symbol)
  const form: FormFilter = (panel.params.form as FormFilter) ?? 'All'

  if (!symbol) return <Empty title="No security loaded" hint="Type a ticker such as AAPL and press Enter" />

  if (query.error?.status === 501) {
    return (
      <Empty
        title="SEC filings need a contact address"
        hint={<>Add <code>SEC_USER_AGENT=&quot;MoneyBloom you@example.com&quot;</code> to backend/.env and restart.</>}
      />
    )
  }

  return (
    <div className="panel-col">
      <QueryView
        query={query}
        isEmpty={(d) => !d.length}
        empty={<Empty title={`No filings found for ${symbol}`} hint="EDGAR has no record of this ticker" />}
      >
        {(filings) => {
          const filtered = filings.filter((f) => matches(f, form))
          return (
            <>
              <Toolbar>
                <Segmented
                  label="Filing type"
                  value={form}
                  options={FORM_OPTIONS.map((o) => ({ value: o, label: o }))}
                  onChange={(f) => setParams({ form: f })}
                />
                <span className="toolbar-spacer" />
                <span className="muted">{filtered.length} {filtered.length === 1 ? 'filing' : 'filings'}</span>
              </Toolbar>
              <div className="panel-scroll fil-scroll">
                <DataTable
                  rows={filtered}
                  columns={COLUMNS}
                  rowKey={(f) => f.accession}
                  onActivate={(f) => window.open(f.url, '_blank', 'noopener,noreferrer')}
                  initialSort={{ key: 'filed', desc: true }}
                  label={`${symbol} SEC filings`}
                  width={width}
                />
              </div>
            </>
          )
        }}
      </QueryView>
    </div>
  )
}
