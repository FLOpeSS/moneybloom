import { useMemo, useState } from 'react'
import { useWorldEconomies } from '../api/client'
import type { EconomyRow } from '../api/types'
import { Segmented, Toolbar } from '../components/Controls'
import { DataTable, type Column } from '../components/DataTable'
import { Empty, QueryView } from '../components/States'
import { dir, fmtCompact, fmtNum } from '../lib/format'
import type { PanelProps } from './registry'

const REGIONS = [
  { value: 'all', label: 'All' },
  { value: 'americas', label: 'Americas' },
  { value: 'europe', label: 'Europe' },
  { value: 'asia', label: 'Asia & Pacific' },
  { value: 'mea', label: 'Middle East & Africa' },
] as const

type RegionId = (typeof REGIONS)[number]['value']

function regionOf(r?: string): Exclude<RegionId, 'all'> | undefined {
  if (!r) return undefined
  if (r === 'Latin America & Caribbean' || r === 'North America') return 'americas'
  if (r === 'Europe & Central Asia') return 'europe'
  if (r === 'East Asia & Pacific' || r === 'South Asia') return 'asia'
  if (r.includes('Middle East') || r.includes('Sub-Saharan Africa')) return 'mea'
  return undefined
}

const money = (id: string) => (r: EconomyRow) => {
  const lv = r.values[id]
  const v = lv?.value
  return <span className="num" title={lv?.date}>{v == null || !isFinite(v) ? '—' : `$${fmtCompact(v)}`}</span>
}

const pct = (id: string, colored = false) => (r: EconomyRow) => {
  const lv = r.values[id]
  const v = lv?.value
  const cls = colored && v != null && isFinite(v) ? ` ${dir(v)}` : ''
  return <span className={`num${cls}`} title={lv?.date}>{v == null || !isFinite(v) ? '—' : `${fmtNum(v, 1)}%`}</span>
}

export default function WorldEconomiesPanel({ panel, setParams, open, width }: PanelProps) {
  const region = (panel.params.region as RegionId) ?? 'all'
  const major = panel.params.major !== false
  const [search, setSearch] = useState('')
  const query = useWorldEconomies()

  const rows = useMemo(() => {
    let r = query.data?.rows ?? []
    if (region !== 'all') r = r.filter((row) => regionOf(row.country.region) === region)
    if (major) {
      r = [...r]
        .sort((a, b) => (b.values['gdp']?.value ?? -Infinity) - (a.values['gdp']?.value ?? -Infinity))
        .slice(0, 40)
    }
    const s = search.trim().toLowerCase()
    if (s) r = r.filter((row) => row.country.name.toLowerCase().includes(s) || row.country.code.toLowerCase().includes(s))
    return r
  }, [query.data, region, major, search])

  const columns: Column<EconomyRow>[] = [
    {
      key: 'country', header: 'Country', sort: (r) => r.country.name,
      cell: (r) => (
        <span className="we-ctry">
          <span className="we-name">{r.country.name}</span>
          <span className="we-code">{r.country.code}</span>
        </span>
      ),
    },
    { key: 'gdp', header: 'GDP', align: 'right', sort: (r) => r.values['gdp']?.value, cell: money('gdp') },
    { key: 'gdp_growth', header: 'Growth %', align: 'right', sort: (r) => r.values['gdp_growth']?.value, cell: pct('gdp_growth', true) },
    { key: 'inflation', header: 'Inflation %', align: 'right', sort: (r) => r.values['inflation']?.value, minPanelWidth: 480, cell: pct('inflation') },
    { key: 'unemployment', header: 'Unemployment %', align: 'right', sort: (r) => r.values['unemployment']?.value, minPanelWidth: 560, cell: pct('unemployment') },
    { key: 'policy_rate', header: 'Policy rate %', align: 'right', sort: (r) => r.values['policy_rate']?.value, minPanelWidth: 640, cell: pct('policy_rate') },
    { key: 'debt', header: 'Debt % GDP', align: 'right', sort: (r) => r.values['debt']?.value, minPanelWidth: 720, cell: pct('debt') },
    { key: 'current_account', header: 'Current acct % GDP', align: 'right', sort: (r) => r.values['current_account']?.value, minPanelWidth: 800, cell: pct('current_account', true) },
    { key: 'gdp_pc', header: 'GDP per capita', align: 'right', sort: (r) => r.values['gdp_pc']?.value, minPanelWidth: 880, cell: money('gdp_pc') },
  ]

  return (
    <div className="panel-col">
      <Toolbar>
        <Segmented
          label="Region"
          value={region}
          options={REGIONS.map((r) => ({ value: r.value, label: r.label }))}
          onChange={(r) => setParams({ region: r })}
        />
        <input
          type="search"
          className="we-search"
          placeholder="Search country"
          aria-label="Search countries"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <label className="we-major">
          <input
            type="checkbox"
            checked={major}
            onChange={(e) => setParams({ major: e.target.checked })}
          />
          <span>Major economies only</span>
        </label>
        <span className="toolbar-spacer" />
        <span className="we-count muted">{rows.length} {rows.length === 1 ? 'country' : 'countries'}</span>
      </Toolbar>
      <QueryView
        query={query}
        isEmpty={(d) => !d.rows?.length}
        empty={<Empty title="No economy data" hint="The World Bank source may be unavailable" />}
      >
        {(d) => (
          <div className="panel-scroll">
            {d.partial && (
              <div className="we-partial" role="status">Some figures are still loading from the World Bank and will fill in within a few minutes.</div>
            )}
            {rows.length === 0 ? (
              <Empty title="No countries match" hint="Try a different search or region" />
            ) : (
              <DataTable
                rows={rows}
                columns={columns}
                rowKey={(r) => r.country.code}
                initialSort={{ key: 'gdp', desc: true }}
                onActivate={(r) => open('CTRY', null, { newPanel: true, params: { country: r.country.code } })}
                label="World economies"
                width={width}
              />
            )}
          </div>
        )}
      </QueryView>
    </div>
  )
}
