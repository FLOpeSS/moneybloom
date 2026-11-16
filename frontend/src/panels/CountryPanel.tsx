import { useEffect, useMemo, useRef, useState } from 'react'
import { useQueryClient, type QueryClient, type UseQueryResult } from '@tanstack/react-query'
import { Activity, AlertTriangle, Download, Flame, Mountain, Star, StarOff, Sun, Waves, Wind } from 'lucide-react'
import {
  ApiError, useAirTraffic, useCountries, useCountryAlerts, useCountryEconomy, useCountryEvents,
  useCountryNews, useCountryProfile, useCountrySanctions, useQuotes,
} from '../api/client'
import type {
  AirTraffic, Country, CountryAlerts, CountryEconomy, CountryProfile, CountrySanctions, Election,
  EventFeed, GeoEvent, Hazard, Indicator, NewsItem, SanctionEntry, TravelAdvisory,
} from '../api/types'
import { Segmented, Sparkline, Toolbar } from '../components/Controls'
import { Change } from '../components/Num'
import { Empty, ErrorState, Loading, QueryView } from '../components/States'
import { TimeChart } from '../components/TimeChart'
import { dir, fmtAgo, fmtCompact, fmtChange, fmtDate, fmtNum, fmtPct, fmtPrice, fmtWhen } from '../lib/format'
import { compareHref, linkProps, mapHref, useRoute } from '../shell/router'
import { useIntel } from '../state/intel'
import type { PanelProps } from './registry'

type Tab = 'overview' | 'situation' | 'politics' | 'people' | 'security' | 'economy' | 'notes'
type Category = 'people' | 'security' | 'economy'
type NewsLang = 'en' | 'local'

const TABS: { value: Tab; label: string }[] = [
  { value: 'overview', label: 'Overview' },
  { value: 'situation', label: 'Situation' },
  { value: 'politics', label: 'Politics' },
  { value: 'people', label: 'People' },
  { value: 'security', label: 'Security' },
  { value: 'economy', label: 'Economy' },
  { value: 'notes', label: 'Notes' },
]

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec']

const ADVISORY_LABEL: Record<number, string> = {
  1: 'Exercise normal precautions',
  2: 'Exercise increased caution',
  3: 'Reconsider travel',
  4: 'Do not travel',
}

const ALERT_WORD: Record<'green' | 'orange' | 'red', string> = {
  green: 'Green',
  orange: 'Orange',
  red: 'Red',
}

const HAZARD_ICONS: Record<Hazard['kind'], typeof Activity> = {
  earthquake: Activity,
  flood: Waves,
  cyclone: Wind,
  drought: Sun,
  volcano: Mountain,
  wildfire: Flame,
  tsunami: AlertTriangle,
  other: AlertTriangle,
}

const REGIME_LABEL: Record<number, string> = {
  0: 'Closed autocracy',
  1: 'Electoral autocracy',
  2: 'Electoral democracy',
  3: 'Liberal democracy',
}

const poss = (n: string) => (n.endsWith('s') ? `${n}'` : `${n}'s`)

function fmtObsDate(date: string): string {
  if (date.length === 4) return date
  const [y, m] = date.split('-')
  const mi = Number(m)
  if (!y || !mi || mi < 1 || mi > 12) return date
  return `${MONTHS[mi - 1]} ${y}`
}

function fmtUnits(value: number | null | undefined, units: string): string {
  if (value == null || !isFinite(value)) return '—'
  const a = Math.abs(value)
  const u = units
  let out: string
  if (u === 'US$') out = `$${fmtCompact(a)}`
  else if (u === 'people') out = fmtCompact(a)
  else if (u === '%' || u === '% of GDP') out = `${fmtNum(a, 1)}%`
  else if (u === 'years') out = `${fmtNum(a, 1)} yrs`
  else if (u === 'index') out = fmtNum(a, 1)
  else if (u === 'per km²') out = `${fmtNum(a, 1)}/km²`
  else if (u === 'km²') out = `${fmtCompact(a)} km²`
  else if (u === 'per 100k') out = `${fmtNum(a, 1)} per 100k`
  else out = fmtCompact(a)
  return value < 0 ? `−${out}` : out
}

function changeInfo(ind: Indicator): { text: string; cls: string } | undefined {
  const pts = ind.points
  if (pts.length < 2) return undefined
  const latest = pts[pts.length - 1].value
  const prev = pts[pts.length - 2].value
  if (!isFinite(latest) || !isFinite(prev)) return undefined
  if (ind.units.includes('%')) {
    const pp = latest - prev
    return { text: `${fmtChange(pp, 1)} pp`, cls: dir(pp) }
  }
  if (prev === 0) return undefined
  const pct = ((latest - prev) / Math.abs(prev)) * 100
  return { text: fmtPct(pct, 1), cls: dir(pct) }
}

function isoOfMs(ms: number): string | undefined {
  return ms ? new Date(ms).toISOString() : undefined
}

function fetchedAtOf(data: { fetchedAt?: string } | undefined, updatedAt: number): string | undefined {
  return data?.fetchedAt ?? isoOfMs(updatedAt)
}

function governanceUnits(ind: Indicator): 'democracy' | 'percent' | 'regime' | 'other' {
  if (ind.units === '0–1') return 'democracy'
  if (ind.units === '0–100') return 'percent'
  if (ind.units === 'regime') return 'regime'
  return 'other'
}

function governanceValue(ind: Indicator, value: number | null | undefined): string {
  if (value == null || !isFinite(value)) return '—'
  const u = governanceUnits(ind)
  if (u === 'democracy') return fmtNum(value, 2)
  if (u === 'percent') return `${Math.round(value)}/100`
  if (u === 'regime') return REGIME_LABEL[Math.round(value)] ?? fmtNum(value, 0)
  return fmtUnits(value, ind.units)
}

function governanceFormat(ind: Indicator): (v: number) => string {
  // Regime is categorical (0–3): label only the whole-number ticks, otherwise
  // the axis repeats "Electoral democracy" for 1.6, 1.8, 2.0…
  if (governanceUnits(ind) === 'regime') {
    return (v) => (Math.abs(v - Math.round(v)) < 1e-6 ? governanceValue(ind, v) : '')
  }
  return (v) => governanceValue(ind, v)
}

function inDays(iso: string): number | undefined {
  const t = new Date(iso).getTime()
  if (!isFinite(t)) return undefined
  return Math.round((t - Date.now()) / 86400000)
}

function Provenance({ name, at }: { name: string; at?: string }) {
  return <div className="ctry-source muted">Source: {name}{at ? ` · updated ${fmtAgo(at)} ago` : ''}</div>
}

export default function CountryPanel({ panel, setParams, open, width }: PanelProps) {
  const countryCode = (panel.params.country as string) ?? 'US'
  const tabRaw = panel.params.tab as string | undefined
  const tab: Tab = TABS.some((t) => t.value === tabRaw) ? (tabRaw as Tab) : 'overview'
  const newsLocal = (panel.params.newsLocal as boolean) ?? false

  const countries = useCountries()
  const profile = useCountryProfile(countryCode)
  const route = useRoute()
  const onMapPage = route.page === 'map'

  const watch = useIntel((s) => s.watch)
  const toggleWatch = useIntel((s) => s.toggleWatch)
  const watched = watch.includes(countryCode)

  const meta = countries.data?.find((c) => c.code === countryCode)
  const name = meta?.name ?? profile.data?.name ?? countryCode
  const officialName = profile.data?.officialName && profile.data.officialName !== name ? profile.data.officialName : undefined
  const capital = profile.data?.capital ?? meta?.capital
  const metaLine = [meta?.region, meta?.income, capital].filter(Boolean).join(' · ')

  const countryList = useMemo(() => {
    const list = [...(countries.data ?? [])].sort((a, b) => a.name.localeCompare(b.name))
    if (countryCode && !list.some((c) => c.code === countryCode)) {
      list.unshift({ code: countryCode, name: countryCode } as Country)
    }
    return list
  }, [countries.data, countryCode])

  return (
    <div className="panel-col">
      <Toolbar>
        <select
          className="ctry-select"
          aria-label="Country"
          value={countryCode}
          onChange={(e) => setParams({ country: e.target.value })}
        >
          {countryList.map((c) => <option key={c.code} value={c.code}>{c.name}</option>)}
        </select>
        <span className="toolbar-spacer" />
        <span className="muted">{countryCode}</span>
      </Toolbar>

      <header className="ctry-head">
        {profile.data?.flagUrl && (
          <img className="ctry-flag" src={profile.data.flagUrl} alt={`Flag of ${name}`} loading="lazy" />
        )}
        <div className="ctry-head-body">
          <h2 className="ctry-name">{name}</h2>
          {officialName && <div className="ctry-official">{officialName}</div>}
          {metaLine && <div className="ctry-meta muted">{metaLine}</div>}
        </div>
        <div className="ctry-actions">
          <button
            type="button"
            className="ctry-action"
            aria-pressed={watched}
            title={watched ? `Remove ${name} from the watchlist` : `Add ${name} to the watchlist`}
            onClick={() => toggleWatch(countryCode)}
          >
            {watched ? <StarOff size={13} aria-hidden /> : <Star size={13} aria-hidden />}
            <span>{watched ? 'Watching' : 'Watch'}</span>
          </button>
          <a {...linkProps(compareHref([countryCode]))} className="ctry-action" title={`Compare ${name} with other countries`}>
            Compare
          </a>
          <ExportMenu code={countryCode} name={name} officialName={officialName} />
          {!onMapPage && (
            <a {...linkProps(mapHref(countryCode))} className="ctry-action" title={`Show ${name} on the world map page`}>
              Show on world map
            </a>
          )}
        </div>
      </header>

      <div className="ctry-tabs">
        <Segmented label="Sections" value={tab} options={TABS} onChange={(v) => setParams({ tab: v })} />
      </div>

      <div className="panel-scroll">
        {tab === 'overview' && <Overview profileQ={profile} name={name} setParams={setParams} width={width} />}
        {tab === 'situation' && <Situation code={countryCode} newsLocal={newsLocal} setParams={setParams} />}
        {tab === 'politics' && <Politics profileQ={profile} code={countryCode} name={name} panel={panel} setParams={setParams} />}
        {tab === 'people' && <Indicators code={countryCode} name={name} category="people" panel={panel} setParams={setParams} open={open} isEconomy={false} />}
        {tab === 'security' && <Indicators code={countryCode} name={name} category="security" panel={panel} setParams={setParams} open={open} isEconomy={false} />}
        {tab === 'economy' && <Indicators code={countryCode} name={name} category="economy" panel={panel} setParams={setParams} open={open} isEconomy />}
        {tab === 'notes' && <NotesTab code={countryCode} />}
      </div>
    </div>
  )
}

function ExportMenu({ code, name, officialName }: { code: string; name: string; officialName?: string }) {
  const qc = useQueryClient()
  const notes = useIntel((s) => s.notes[code] ?? '')
  return (
    <details className="ctry-export">
      <summary><Download size={13} aria-hidden /> Export</summary>
      <div className="ctry-export-menu">
        <button type="button" onClick={() => downloadMarkdown(`${code.toLowerCase()}-dossier.md`, buildMarkdown(code, name, officialName, qc, notes))}>
          Markdown
        </button>
        <button type="button" onClick={(e) => printDossier(e.currentTarget)}>Print / PDF</button>
      </div>
    </details>
  )
}

function downloadMarkdown(filename: string, text: string) {
  const blob = new Blob([text], { type: 'text/markdown;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(url)
}

function Overview({ profileQ, name, setParams, width }: {
  profileQ: UseQueryResult<CountryProfile, ApiError>
  name: string
  setParams: PanelProps['setParams']
  width: number
}) {
  if (profileQ.data) {
    const p = profileQ.data
    return (
      <div className="ctry-ov">
        {p.summary && (
          <div className="ctry-summary">
            <p className="ctry-summary-text">{p.summary}</p>
            {p.wikipediaUrl && <a href={p.wikipediaUrl} target="_blank" rel="noreferrer">Read more on Wikipedia</a>}
          </div>
        )}
        <Facts p={p} width={width} />
        {p.borders?.length ? (
          <div className="ctry-section">
            <div className="ctry-section-label">Neighbours</div>
            <div className="ctry-chiprow">
              {p.borders.map((b) => (
                <button key={b.code} type="button" className="ctry-tagchip" title={`Open ${b.name}`} onClick={() => setParams({ country: b.code })}>
                  {b.name}
                </button>
              ))}
            </div>
          </div>
        ) : null}
        {p.memberships?.length ? (
          <div className="ctry-section">
            <div className="ctry-section-label">Member of</div>
            <div className="ctry-chiprow">
              {p.memberships.map((m) => <span key={m} className="ctry-tagchip ctry-tagchip-plain">{m}</span>)}
            </div>
          </div>
        ) : null}
        <div className="ctry-section">
          <Provenance name="Wikidata/Wikipedia" at={p.fetchedAt} />
        </div>
      </div>
    )
  }
  if (profileQ.error) {
    if ((profileQ.error as ApiError).status === 404) return <Empty title="No reference profile for this area" />
    return <ErrorState error={profileQ.error} onRetry={() => profileQ.refetch()} />
  }
  if (profileQ.isLoading) return <Loading label={`Loading ${name}`} />
  return <Empty title="No reference profile for this area" />
}

function Facts({ p, width }: { p: CountryProfile; width: number }) {
  const facts: { label: string; value: string; title?: string }[] = []
  if (p.headOfState) facts.push({ label: 'Head of state', value: p.headOfState })
  if (p.headOfGovernment) facts.push({ label: 'Head of government', value: p.headOfGovernment })
  if (p.government) facts.push({ label: 'Government', value: p.government })
  if (p.capital) facts.push({ label: 'Capital', value: p.capital })
  if (p.population != null) facts.push({ label: 'Population', value: fmtCompact(p.population), title: fmtNum(p.population, 0) })
  if (p.areaKm2 != null) facts.push({ label: 'Area', value: `${fmtNum(p.areaKm2, 0)} km²` })
  if (p.languages?.length) facts.push({ label: 'Languages', value: p.languages.join(', ') })
  if (p.currencies?.length) facts.push({ label: 'Currencies', value: p.currencies.join(', ') })
  if (p.callingCode) facts.push({ label: 'Calling code', value: p.callingCode.startsWith('+') ? p.callingCode : `+${p.callingCode}` })
  if (p.tld) facts.push({ label: 'Internet domain', value: p.tld })
  if (p.drivingSide) facts.push({ label: 'Drives on', value: p.drivingSide.charAt(0).toUpperCase() + p.drivingSide.slice(1) })
  if (p.timeZones?.length) facts.push({ label: 'Time zones', value: p.timeZones.join(', ') })
  if (!facts.length) return null

  return (
    <dl className={`ctry-facts${width > 520 ? ' ctry-facts-2' : ''}`}>
      {facts.map((f) => (
        <div className="ctry-fact" key={f.label}>
          <dt>{f.label}</dt>
          <dd title={f.title}>{f.value}</dd>
        </div>
      ))}
    </dl>
  )
}

function Situation({ code, newsLocal, setParams }: {
  code: string
  newsLocal: boolean
  setParams: PanelProps['setParams']
}) {
  const alerts = useCountryAlerts(code)
  const events7 = useCountryEvents(code, '7d')
  const events30 = useCountryEvents(code, '30d')
  const sanctions = useCountrySanctions(code)
  const news = useCountryNews(code, 30, newsLocal)

  return (
    <div className="ctry-sit">
      <QueryView query={alerts} loadingLabel="Loading situation">
        {(d) => (
          <>
            <AdvisoryCard advisory={d.advisory} at={fetchedAtOf(d, alerts.dataUpdatedAt)} />
            <Hazards hazards={d.hazards} at={fetchedAtOf(d, alerts.dataUpdatedAt)} />
          </>
        )}
      </QueryView>

      <QueryView query={events7} loadingLabel="Loading live events">
        {(feed) => (
          <>
            <ConflictSignals events={feed.events} at={feed.fetchedAt} />
            <Outages events={feed.events} at={feed.fetchedAt} />
          </>
        )}
      </QueryView>

      <QueryView query={events30} loadingLabel="Loading disease outbreaks">
        {(feed) => <Outbreaks events={feed.events} at={feed.fetchedAt} />}
      </QueryView>

      <SanctionsSection query={sanctions} />

      <AirSection code={code} />

      <div className="ctry-section">
        <div className="ctry-section-head">
          <span className="ctry-section-label">News</span>
          <Segmented<NewsLang>
            label="News language"
            value={newsLocal ? 'local' : 'en'}
            options={[{ value: 'en', label: 'English' }, { value: 'local', label: 'Local language' }]}
            onChange={(v) => setParams({ newsLocal: v === 'local' })}
          />
        </div>
        <QueryView query={news} isEmpty={(d) => !d.length} loadingLabel="Loading news" empty={<Empty title="No recent news for this country" />}>
          {(items) => <NewsList items={items} />}
        </QueryView>
        <Provenance name="Google News" at={isoOfMs(news.dataUpdatedAt)} />
      </div>
    </div>
  )
}

function AdvisoryCard({ advisory, at }: { advisory?: TravelAdvisory; at?: string }) {
  if (!advisory) {
    return (
      <div className="ctry-section">
        <div className="ctry-muted">No US travel advisory on record</div>
        <Provenance name="US State Dept" at={at} />
      </div>
    )
  }
  return (
    <div className={`ctry-advisory ctry-advisory-${advisory.level}`}>
      <div className="ctry-advisory-label">
        <strong>Level {advisory.level}</strong> · {ADVISORY_LABEL[advisory.level]}
      </div>
      {advisory.summary && <p className="ctry-advisory-summary">{advisory.summary}</p>}
      <div className="ctry-advisory-meta">
        {advisory.updated && <span className="muted">Updated {fmtDate(advisory.updated)}</span>}
        <a href={advisory.url} target="_blank" rel="noreferrer">Full advisory (US State Dept)</a>
      </div>
      <Provenance name="US State Dept" at={at} />
    </div>
  )
}

function Hazards({ hazards, at }: { hazards: Hazard[]; at?: string }) {
  const cutoff = Date.now() - 120 * 86400000
  const recent = hazards
    .filter((h) => new Date(h.time).getTime() >= cutoff)
    .sort((a, b) => new Date(b.time).getTime() - new Date(a.time).getTime())
  return (
    <div className="ctry-section">
      <div className="ctry-section-label">Hazards</div>
      {recent.length ? (
        <div className="ctry-hazards">
          {recent.map((h) => <HazardRow key={`${h.time}-${h.title}`} h={h} />)}
        </div>
      ) : (
        <div className="ctry-muted">No recent disasters or M4.5+ earthquakes</div>
      )}
      <Provenance name="GDACS/USGS" at={at} />
    </div>
  )
}

function HazardRow({ h }: { h: Hazard }) {
  const Icon = HAZARD_ICONS[h.kind] ?? AlertTriangle
  return (
    <div className="ctry-hazard">
      <Icon size={14} className="ctry-hazard-icon" aria-hidden />
      <div className="ctry-hazard-main">
        {h.url ? <a href={h.url} target="_blank" rel="noreferrer">{h.title}</a> : <span>{h.title}</span>}
      </div>
      {h.alert && (
        <span className={`ctry-alertchip ctry-alertchip-${h.alert}`}>
          <span className="ctry-alertdot" aria-hidden />
          {ALERT_WORD[h.alert]}
        </span>
      )}
      <span className="ctry-hazard-time muted num">{fmtWhen(h.time)}</span>
    </div>
  )
}

function ConflictSignals({ events, at }: { events: GeoEvent[]; at?: string }) {
  const signals = events
    .filter((e) => e.kind === 'conflict' || e.kind === 'protest')
    .sort((a, b) => new Date(b.time).getTime() - new Date(a.time).getTime())
  return (
    <div className="ctry-section">
      <div className="ctry-section-label">Conflict &amp; protest signals</div>
      <div className="ctry-countline num">{signals.length} signal{signals.length === 1 ? '' : 's'} in the last 7 days</div>
      {signals.length > 0 && (
        <div className="ctry-siglist">
          {signals.slice(0, 12).map((s) => <SignalRow key={s.id} s={s} />)}
        </div>
      )}
      <div className="ctry-unverified muted">News-derived signals (GDELT) — unverified, machine-coded from media reports</div>
      <Provenance name="GDELT" at={at} />
    </div>
  )
}

function SignalRow({ s }: { s: GeoEvent }) {
  return (
    <div className="ctry-sig">
      <span className="ctry-sig-time muted num">{fmtAgo(s.time)}</span>
      <div className="ctry-sig-main">
        {s.url ? <a href={s.url} target="_blank" rel="noreferrer">{s.title}</a> : <span>{s.title}</span>}
      </div>
    </div>
  )
}

function Outages({ events, at }: { events: GeoEvent[]; at?: string }) {
  const outages = events
    .filter((e) => e.kind === 'outage')
    .sort((a, b) => new Date(b.time).getTime() - new Date(a.time).getTime())
  return (
    <div className="ctry-section">
      <div className="ctry-section-label">Internet outages</div>
      {outages.length ? (
        <div className="ctry-siglist">{outages.map((s) => <SignalRow key={s.id} s={s} />)}</div>
      ) : (
        <div className="ctry-muted">None reported</div>
      )}
      <Provenance name="IODA" at={at} />
    </div>
  )
}

function Outbreaks({ events, at }: { events: GeoEvent[]; at?: string }) {
  const outbreaks = events
    .filter((e) => e.kind === 'outbreak')
    .sort((a, b) => new Date(b.time).getTime() - new Date(a.time).getTime())
  return (
    <div className="ctry-section">
      <div className="ctry-section-label">Disease outbreaks</div>
      {outbreaks.length ? (
        <div className="ctry-siglist">{outbreaks.map((s) => <SignalRow key={s.id} s={s} />)}</div>
      ) : (
        <div className="ctry-muted">None reported</div>
      )}
      <Provenance name="WHO" at={at} />
    </div>
  )
}

function SanctionsSection({ query }: { query: UseQueryResult<CountrySanctions, ApiError> }) {
  const [showAll, setShowAll] = useState(false)
  if (query.data) {
    const d = query.data
    const at = fetchedAtOf(d, query.dataUpdatedAt)
    return (
      <div className="ctry-section">
        <div className="ctry-section-label">Sanctions (OFAC)</div>
        {d.total === 0 ? (
          <div className="ctry-muted">No OFAC designations linked to this country</div>
        ) : (
          <>
            <div className="ctry-totals">
              <span className="ctry-total-chip"><span className="ctry-total-label">Entities</span><span className="ctry-total-val num">{d.entities}</span></span>
              <span className="ctry-total-chip"><span className="ctry-total-label">Individuals</span><span className="ctry-total-val num">{d.individuals}</span></span>
              <span className="ctry-total-chip"><span className="ctry-total-label">Vessels</span><span className="ctry-total-val num">{d.vessels}</span></span>
              <span className="ctry-total-chip"><span className="ctry-total-label">Aircraft</span><span className="ctry-total-val num">{d.aircraft}</span></span>
              <span className="ctry-total-chip"><span className="ctry-total-label">Total</span><span className="ctry-total-val num">{d.total}</span></span>
            </div>
            {d.programs?.length > 0 && (
              <>
                <div className="ctry-sub-label">Programs</div>
                <div className="ctry-chiprow">
                  {d.programs.map((p) => (
                    <span key={p.name} className="ctry-tagchip ctry-tagchip-plain">{p.name} <span className="ctry-chipcount num">{p.count}</span></span>
                  ))}
                </div>
              </>
            )}
            {d.sample?.length > 0 && (
              <>
                <div className="ctry-sub-label">Sample entries</div>
                <div className="ctry-sanc-list">
                  {(showAll ? d.sample : d.sample.slice(0, 8)).map((s) => <SanctionRow key={s.id} s={s} />)}
                </div>
                {d.sample.length > 8 && (
                  <button type="button" className="ctry-showall" onClick={() => setShowAll((v) => !v)}>
                    {showAll ? 'Show fewer' : `Show all (${d.sample.length})`}
                  </button>
                )}
              </>
            )}
          </>
        )}
        <Provenance name="OFAC" at={at} />
      </div>
    )
  }
  if (query.error) return <ErrorState error={query.error} onRetry={() => query.refetch()} />
  if (query.isLoading) return <Loading label="Loading sanctions" />
  return <div className="ctry-section"><Provenance name="OFAC" /></div>
}

function SanctionRow({ s }: { s: SanctionEntry }) {
  return (
    <div className="ctry-sanc">
      <span className="ctry-sanc-name">{s.name}</span>
      <span className="ctry-sanc-type muted">{s.type}</span>
      {s.programs?.length > 0 && <span className="ctry-sanc-programs muted">{s.programs.join(', ')}</span>}
    </div>
  )
}

function AirSection({ code }: { code: string }) {
  const [enabled, setEnabled] = useState(false)
  const air = useAirTraffic(code, enabled)
  const note = <div className="ctry-airnote muted">Positions from OpenSky Network; aircraft inside the country's bounding box</div>
  if (!enabled) {
    return (
      <div className="ctry-section">
        <div className="ctry-section-label">Air traffic now</div>
        <button type="button" className="ctry-airbtn" onClick={() => setEnabled(true)}>Load live aircraft</button>
        {note}
      </div>
    )
  }
  if (air.error) {
    return (
      <div className="ctry-section">
        <div className="ctry-section-label">Air traffic now</div>
        <ErrorState error={air.error} onRetry={() => air.refetch()} />
        {note}
      </div>
    )
  }
  if (air.isLoading || !air.data) {
    return (
      <div className="ctry-section">
        <div className="ctry-section-label">Air traffic now</div>
        <Loading label="Loading live aircraft" />
        {note}
      </div>
    )
  }
  const d = air.data
  return (
    <div className="ctry-section">
      <div className="ctry-section-label">Air traffic now</div>
      <div className="ctry-countline num">{d.count} aircraft in the air now</div>
      {d.byOrigin?.length > 0 && (
        <div className="ctry-chiprow">
          {d.byOrigin.slice(0, 12).map((o) => (
            <span key={o.name} className="ctry-tagchip ctry-tagchip-plain">{o.name || 'Unknown'} <span className="ctry-chipcount num">{o.count}</span></span>
          ))}
        </div>
      )}
      {note}
      <Provenance name="OpenSky" at={fetchedAtOf(d, air.dataUpdatedAt)} />
    </div>
  )
}

function NewsList({ items }: { items: NewsItem[] }) {
  return (
    <div className="ctry-section">
      <div className="ctry-section-label">News</div>
      <div className="ctry-news">
        {items.map((it) => (
          <article key={it.id} className="ctry-news-row">
            <span className="ctry-news-time muted num">{fmtAgo(it.published)}</span>
            <div className="ctry-news-main">
              <a className="ctry-news-title" href={it.url} target="_blank" rel="noreferrer">{it.title}</a>
              <div className="ctry-news-pub muted">{it.publisher}</div>
            </div>
          </article>
        ))}
      </div>
    </div>
  )
}

function Politics({ profileQ, code, name, panel, setParams }: {
  profileQ: UseQueryResult<CountryProfile, ApiError>
  code: string
  name: string
  panel: PanelProps['panel']
  setParams: PanelProps['setParams']
}) {
  const econ = useCountryEconomy(code)
  return (
    <div className="ctry-pol">
      <QueryView query={profileQ} loadingLabel={`Loading ${poss(name)} politics`}>
        {(p) => <PoliticsFacts p={p} />}
      </QueryView>
      <QueryView
        query={econ}
        isEmpty={(d) => !d.indicators?.some((i) => i.category === 'governance')}
        loadingLabel="Loading governance indices"
        empty={<Empty title="No governance data for this country" hint="The Our World in Data source may not cover this country" />}
      >
        {(d) => {
          const inds = d.indicators.filter((i) => i.category === 'governance')
          return <GovernanceGrid country={d.country} indicators={inds} panel={panel} setParams={setParams} at={fetchedAtOf(d, econ.dataUpdatedAt)} />
        }}
      </QueryView>
    </div>
  )
}

function PoliticsFacts({ p }: { p: CountryProfile }) {
  const nextIn = p.nextElection ? inDays(p.nextElection.date) : undefined
  const rows: { label: string; value: React.ReactNode }[] = []
  if (p.headOfState) rows.push({ label: 'Head of state', value: p.headOfState })
  if (p.headOfGovernment) rows.push({ label: 'Head of government', value: p.headOfGovernment })
  if (p.government) rows.push({ label: 'Government', value: p.government })
  if (p.legislature) rows.push({ label: 'Legislature', value: p.legislature })
  if (p.rulingParties?.length) rows.push({ label: 'Ruling parties', value: <span className="ctry-chiprow">{p.rulingParties.map((r) => <span key={r} className="ctry-tagchip ctry-tagchip-plain">{r}</span>)}</span> })
  if (p.lastElection) rows.push({ label: 'Last election', value: <ElectionLine e={p.lastElection} /> })
  if (p.nextElection) rows.push({ label: 'Next election', value: <ElectionLine e={p.nextElection} inDays={nextIn} /> })

  return (
    <div className="ctry-section">
      <div className="ctry-section-label">Politics</div>
      <dl className="ctry-facts ctry-facts-2">
        {rows.map((r) => (
          <div className="ctry-fact" key={r.label}>
            <dt>{r.label}</dt>
            <dd>{r.value}</dd>
          </div>
        ))}
      </dl>
      <Provenance name="Wikidata/Wikipedia" at={p.fetchedAt} />
    </div>
  )
}

function ElectionLine({ e, inDays }: { e: Election; inDays?: number }) {
  return (
    <span className="ctry-election">
      {e.url ? <a href={e.url} target="_blank" rel="noreferrer">{e.name}</a> : <span>{e.name}</span>}
      <span className="muted">{fmtDate(e.date)}</span>
      {inDays != null && inDays >= 0 && <span className="ctry-elex-days num">in {inDays} day{inDays === 1 ? '' : 's'}</span>}
    </span>
  )
}

function GovernanceGrid({ country, indicators, panel, setParams, at }: {
  country: Country
  indicators: Indicator[]
  panel: PanelProps['panel']
  setParams: PanelProps['setParams']
  at?: string
}) {
  const wanted = panel.params.ind as string | undefined
  const selected = (wanted && indicators.find((i) => i.id === wanted)) || indicators[0]
  return (
    <div className="ctry-section">
      <div className="ctry-section-label">Governance indices</div>
      {selected && selected.points.length > 0 && (
        <figure className="ctry-figure">
          <figcaption className="ctry-caption">
            <strong>{selected.title}</strong>
            <span className="muted">
              {' '}{selected.units} · {fmtObsDate(selected.points[0].date)}–{fmtObsDate(selected.points[selected.points.length - 1].date)} · Our World in Data
            </span>
          </figcaption>
          <div className="ctry-chart">
            <TimeChart
              label={`${country.name} — ${selected.title}`}
              points={selected.points.map((p) => ({
                time: p.date.length === 4 ? `${p.date}-01-01` : `${p.date}-01`,
                value: p.value,
              }))}
              kind="line"
              volume={false}
              format={governanceFormat(selected)}
            />
          </div>
        </figure>
      )}
      <div className="ctry-grid">
        {indicators.map((ind) => {
          const pts = ind.points
          const latest = pts[pts.length - 1]
          const isSel = selected?.id === ind.id
          return (
            <button
              key={ind.id}
              type="button"
              className={`ctry-tile${isSel ? ' selected' : ''}`}
              aria-pressed={isSel}
              onClick={() => setParams({ ind: ind.id })}
            >
              <span className="ctry-tile-title">{ind.title}</span>
              <span className="ctry-tile-value num">{governanceValue(ind, latest?.value)}</span>
              <span className="ctry-tile-meta">
                <span className="muted">{latest ? fmtObsDate(latest.date) : '—'}</span>
              </span>
              <Sparkline values={pts.slice(-15).map((p) => p.value)} />
            </button>
          )
        })}
      </div>
      <div className="ctry-note muted">Higher is better for democracy, press freedom and corruption perceptions. Sources: V-Dem, RSF, Transparency International via Our World in Data.</div>
      <Provenance name="Our World in Data" at={at} />
    </div>
  )
}

function Indicators({ code, name, category, panel, setParams, open, isEconomy }: {
  code: string
  name: string
  category: Category
  panel: PanelProps['panel']
  setParams: PanelProps['setParams']
  open: PanelProps['open']
  isEconomy: boolean
}) {
  const query = useCountryEconomy(code)
  return (
    <QueryView
      query={query}
      isEmpty={(d) => !d.indicators?.length}
      loadingLabel={`Loading ${poss(name)} economy`}
      empty={<Empty title="No data for this country" hint="The World Bank source may not cover this country" />}
    >
      {(d) => {
        const indicators = d.indicators.filter((i) => i.category === category)
        if (!indicators.length) return <Empty title="No data for this country" />
        return (
          <>
            <IndicatorsBody country={d.country} indicators={indicators} panel={panel} setParams={setParams} open={open} isEconomy={isEconomy} />
            <div className="ctry-section">
              <Provenance name="World Bank" at={fetchedAtOf(d, query.dataUpdatedAt)} />
            </div>
          </>
        )
      }}
    </QueryView>
  )
}

function IndicatorsBody({ country, indicators, panel, setParams, open, isEconomy }: {
  country: Country
  indicators: Indicator[]
  panel: PanelProps['panel']
  setParams: PanelProps['setParams']
  open: PanelProps['open']
  isEconomy: boolean
}) {
  const fxSym = country.currency && country.currency !== 'USD' ? `USD-${country.currency}` : undefined
  const etfSym = country.etf || undefined
  const syms = [fxSym, etfSym].filter((x): x is string => !!x)
  const quotes = useQuotes(syms)
  const bySym = new Map((quotes.data ?? []).map((q) => [q.symbol, q]))
  const fxQuote = fxSym ? bySym.get(fxSym) : undefined
  const etfQuote = etfSym ? bySym.get(etfSym) : undefined

  const wanted = panel.params.ind as string | undefined
  const selected =
    (wanted && indicators.find((i) => i.id === wanted)) ||
    indicators.find((i) => i.id === 'gdp_growth') ||
    indicators[0]

  return (
    <>
      {isEconomy && (fxSym || etfSym) && (
        <div className="ctry-chips">
          {fxSym && (
            <button type="button" className="ctry-chip" title={`Open ${fxSym} chart`} onClick={() => open('GP', fxSym, { newPanel: true })}>
              <span className="ctry-chip-sym num">{fxSym.replace('-', '/')}</span>
              <span className="num">{fmtPrice(fxQuote?.price)}</span>
              <Change value={fxQuote?.changePct} pct dp={1} />
            </button>
          )}
          {etfSym && (
            <button type="button" className="ctry-chip" title={`Open ${etfSym} chart`} onClick={() => open('GP', etfSym, { newPanel: true })}>
              <span className="ctry-chip-sym num">{etfSym}</span>
              <span className="num">{fmtPrice(etfQuote?.price)}</span>
              <Change value={etfQuote?.changePct} pct dp={1} />
            </button>
          )}
        </div>
      )}

      {selected && selected.points.length > 0 && (
        <figure className="ctry-figure">
          <figcaption className="ctry-caption">
            <strong>{selected.title}</strong>
            <span className="muted">
              {' '}{selected.units} · {fmtObsDate(selected.points[0].date)}–{fmtObsDate(selected.points[selected.points.length - 1].date)} · {selected.source === 'bis' ? 'BIS' : 'World Bank'}
            </span>
          </figcaption>
          <div className="ctry-chart">
            <TimeChart
              label={`${country.name} — ${selected.title}`}
              points={selected.points.map((p) => ({
                time: p.date.length === 4 ? `${p.date}-01-01` : `${p.date}-01`,
                value: p.value,
              }))}
              kind={selected.id === 'policy_rate' ? 'line' : 'area'}
              volume={false}
              format={(v) => fmtUnits(v, selected.units)}
            />
          </div>
        </figure>
      )}

      <div className="ctry-grid">
        {indicators.map((ind) => {
          const pts = ind.points
          const latest = pts[pts.length - 1]
          const isSel = selected?.id === ind.id
          const chg = changeInfo(ind)
          return (
            <button
              key={ind.id}
              type="button"
              className={`ctry-tile${isSel ? ' selected' : ''}`}
              aria-pressed={isSel}
              onClick={() => setParams({ ind: ind.id })}
            >
              <span className="ctry-tile-title">{ind.title}</span>
              <span className="ctry-tile-value num">{fmtUnits(latest?.value, ind.units)}</span>
              <span className="ctry-tile-meta">
                <span className="muted">{latest ? fmtObsDate(latest.date) : '—'}</span>
                {chg && <span className={`num ${chg.cls}`}>{chg.text}</span>}
              </span>
              <Sparkline values={pts.slice(-15).map((p) => p.value)} />
            </button>
          )
        })}
      </div>
    </>
  )
}

function NotesTab({ code }: { code: string }) {
  const setNote = useIntel((s) => s.setNote)
  const [value, setValue] = useState(() => useIntel.getState().notes[code] ?? '')
  const timer = useRef<number | undefined>(undefined)
  useEffect(() => { setValue(useIntel.getState().notes[code] ?? '') }, [code])
  useEffect(() => () => window.clearTimeout(timer.current), [])
  const onChange = (text: string) => {
    setValue(text)
    window.clearTimeout(timer.current)
    timer.current = window.setTimeout(() => setNote(code, text), 400)
  }
  return (
    <div className="ctry-notes">
      <label className="ctry-notes-label" htmlFor={`ctry-notes-${code}`}>Analyst notes — saved in this browser</label>
      <textarea
        id={`ctry-notes-${code}`}
        className="ctry-notes-input"
        value={value}
        onChange={(e) => onChange(e.target.value)}
        placeholder="Write your assessment here (markdown supported)…"
      />
      <div className="ctry-notes-count num">{value.length.toLocaleString('en-US')} characters</div>
    </div>
  )
}

// ---- Markdown export ----

function srcLabel(qc: QueryClient, key: unknown[], fetchedAt?: string): string {
  const at = fetchedAt ?? isoOfMs(qc.getQueryState(key)?.dataUpdatedAt ?? 0)
  return at ? `updated ${fmtAgo(at)} ago` : 'not loaded'
}

function buildMarkdown(code: string, name: string, officialName: string | undefined, qc: QueryClient, notesText: string): string {
  const get = <T,>(key: unknown[]): T | undefined => qc.getQueryData(key) as T | undefined
  const profile = get<CountryProfile>(['intel-profile', code])
  const alerts = get<CountryAlerts>(['intel-alerts', code])
  const econ = get<CountryEconomy>(['economy', code])
  const sanctions = get<CountrySanctions>(['sanctions', code])
  const events7 = get<EventFeed>(['country-events', code, '7d'])
  const events30 = get<EventFeed>(['country-events', code, '30d'])
  const air = get<AirTraffic>(['air', code])

  const out: string[] = []
  out.push(`# ${name}`)
  if (officialName) out.push(`*${officialName}*`)
  out.push('')
  out.push(`Generated: ${new Date().toISOString()}`)
  out.push('')

  out.push('## Key facts')
  if (profile) {
    const facts: [string, string][] = []
    if (profile.headOfState) facts.push(['Head of state', profile.headOfState])
    if (profile.headOfGovernment) facts.push(['Head of government', profile.headOfGovernment])
    if (profile.government) facts.push(['Government', profile.government])
    if (profile.capital) facts.push(['Capital', profile.capital])
    if (profile.population != null) facts.push(['Population', fmtNum(profile.population, 0)])
    if (profile.areaKm2 != null) facts.push(['Area', `${fmtNum(profile.areaKm2, 0)} km²`])
    if (profile.languages?.length) facts.push(['Languages', profile.languages.join(', ')])
    if (profile.currencies?.length) facts.push(['Currencies', profile.currencies.join(', ')])
    if (profile.callingCode) facts.push(['Calling code', profile.callingCode.startsWith('+') ? profile.callingCode : `+${profile.callingCode}`])
    if (profile.tld) facts.push(['Internet domain', profile.tld])
    for (const [k, v] of facts) out.push(`- ${k}: ${v}`)
  } else {
    out.push('not loaded')
  }
  out.push('')

  out.push('## Travel advisory')
  if (alerts?.advisory) {
    const a = alerts.advisory
    out.push(`Level ${a.level} — ${ADVISORY_LABEL[a.level]}`)
    if (a.summary) out.push(a.summary)
  } else if (alerts) {
    out.push('No US travel advisory on record')
  } else {
    out.push('not loaded')
  }
  out.push('')

  out.push('## Indicators')
  if (econ) {
    const cats: [string, Indicator['category']][] = [
      ['Economy', 'economy'], ['People', 'people'], ['Security', 'security'], ['Governance', 'governance'],
    ]
    for (const [label, cat] of cats) {
      const inds = econ.indicators.filter((i) => i.category === cat)
      if (!inds.length) continue
      out.push(`### ${label}`)
      for (const ind of inds) {
        const latest = ind.points[ind.points.length - 1]
        if (!latest) continue
        const val = cat === 'governance' ? governanceValue(ind, latest.value) : fmtUnits(latest.value, ind.units)
        out.push(`- ${ind.title}: ${val} (${latest.date})`)
      }
    }
  } else {
    out.push('not loaded')
  }
  out.push('')

  out.push('## Politics')
  if (profile) {
    if (profile.legislature) out.push(`- Legislature: ${profile.legislature}`)
    if (profile.rulingParties?.length) out.push(`- Ruling parties: ${profile.rulingParties.join(', ')}`)
    if (profile.lastElection) out.push(`- Last election: ${profile.lastElection.name} (${profile.lastElection.date})`)
    if (profile.nextElection) {
      const nd = inDays(profile.nextElection.date)
      const extra = nd != null && nd >= 0 ? ` — in ${nd} day${nd === 1 ? '' : 's'}` : ''
      out.push(`- Next election: ${profile.nextElection.name} (${profile.nextElection.date})${extra}`)
    }
  } else {
    out.push('not loaded')
  }
  out.push('')

  out.push('## Sanctions (OFAC)')
  if (sanctions) {
    if (sanctions.total === 0) out.push('No OFAC designations linked to this country')
    else {
      out.push(`- Entities: ${sanctions.entities}`)
      out.push(`- Individuals: ${sanctions.individuals}`)
      out.push(`- Vessels: ${sanctions.vessels}`)
      out.push(`- Aircraft: ${sanctions.aircraft}`)
      out.push(`- Total: ${sanctions.total}`)
    }
  } else {
    out.push('not loaded')
  }
  out.push('')

  const signals = (events7?.events ?? [])
    .filter((e) => e.kind === 'conflict' || e.kind === 'protest')
    .sort((a, b) => new Date(b.time).getTime() - new Date(a.time).getTime())
  out.push('## Conflict & protest signals')
  if (events7) {
    out.push(`${signals.length} signal${signals.length === 1 ? '' : 's'} in the last 7 days`)
    for (const s of signals.slice(0, 10)) {
      out.push(`- ${s.url ? `[${s.title}](${s.url})` : s.title} — ${fmtAgo(s.time)} ago`)
    }
  } else {
    out.push('not loaded')
  }
  out.push('')

  out.push('## Hazards')
  if (alerts) {
    const cutoff = Date.now() - 120 * 86400000
    const recent = alerts.hazards
      .filter((h) => new Date(h.time).getTime() >= cutoff)
      .sort((a, b) => new Date(b.time).getTime() - new Date(a.time).getTime())
    for (const h of recent.slice(0, 10)) {
      out.push(`- ${h.url ? `[${h.title}](${h.url})` : h.title} — ${fmtAgo(h.time)} ago`)
    }
    if (!recent.length) out.push('None reported')
  } else {
    out.push('not loaded')
  }
  out.push('')

  out.push('## Analyst notes')
  out.push(notesText.trim() ? notesText.trim() : 'No notes for this country')
  out.push('')

  out.push('## Sources')
  out.push(`- Wikidata/Wikipedia — ${srcLabel(qc, ['intel-profile', code], profile?.fetchedAt)}`)
  out.push(`- US State Dept — ${srcLabel(qc, ['intel-alerts', code], alerts?.fetchedAt)}`)
  out.push(`- GDACS/USGS — ${srcLabel(qc, ['intel-alerts', code], alerts?.fetchedAt)}`)
  out.push(`- GDELT — ${srcLabel(qc, ['country-events', code, '7d'], events7?.fetchedAt)}`)
  out.push(`- IODA — ${srcLabel(qc, ['country-events', code, '7d'], events7?.fetchedAt)}`)
  out.push(`- WHO — ${srcLabel(qc, ['country-events', code, '30d'], events30?.fetchedAt)}`)
  out.push(`- OFAC — ${srcLabel(qc, ['sanctions', code], sanctions?.fetchedAt)}`)
  out.push(`- OpenSky — ${srcLabel(qc, ['air', code], air?.fetchedAt)}`)
  out.push(`- Google News — ${srcLabel(qc, ['intel-news', code, 30, false])}`)
  out.push(`- World Bank — ${srcLabel(qc, ['economy', code], econ?.fetchedAt)}`)
  out.push(`- BIS — ${srcLabel(qc, ['economy', code], econ?.fetchedAt)}`)
  out.push(`- Our World in Data — ${srcLabel(qc, ['economy', code], econ?.fetchedAt)}`)

  return out.join('\n')
}

/** Print only this dossier: mark its panel, hide everything else via the
 *  print stylesheet (body.printing-dossier), then clean up. */
function printDossier(from: HTMLElement) {
  const pf = from.closest('.pf')
  pf?.classList.add('print-target')
  document.body.classList.add('printing-dossier')
  const done = () => {
    document.body.classList.remove('printing-dossier')
    pf?.classList.remove('print-target')
  }
  window.addEventListener('afterprint', done, { once: true })
  window.print()
}
