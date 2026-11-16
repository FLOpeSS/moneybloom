import { geoNaturalEarth1, geoPath, type GeoProjection } from 'd3-geo'
import { Minus, Plus, RotateCcw } from 'lucide-react'
import { memo, useCallback, useEffect, useMemo, useRef, useState } from 'react'
import type { MouseEvent as ReactMouseEvent, PointerEvent as ReactPointerEvent, RefObject, WheelEvent as ReactWheelEvent } from 'react'
import world from '../assets/world-110m.json'
import { useAdvisories, useEvents, useSanctionsMap, useWorldEconomies } from '../api/client'
import type { EconomyRow, EventFeed, EventKind, EventWindow, GeoEvent, TravelAdvisory, WorldEconomies } from '../api/types'
import { Segmented, Toolbar } from '../components/Controls'
import { Empty, ErrorState, Loading, QueryView } from '../components/States'
import { fmtAgo, fmtCompact, fmtDate, fmtNum } from '../lib/format'
import { useWorkspace } from '../state/workspace'
import type { PanelProps } from './registry'

type EconomyInd =
  | 'gdp_growth' | 'inflation' | 'policy_rate' | 'unemployment' | 'debt' | 'current_account' | 'gdp_pc'
  | 'life_expectancy' | 'internet' | 'urban' | 'military_gdp' | 'homicide'
  | 'hdi' | 'democracy' | 'press_freedom' | 'corruption' | 'regime'
type IndId = EconomyInd | 'advisory' | 'sanctions'

interface IndGroup { group: string; options: { id: IndId; label: string }[] }

const IND_GROUPS: IndGroup[] = [
  {
    group: 'Risk',
    options: [
      { id: 'advisory', label: 'Travel risk (US advisory)' },
      { id: 'sanctions', label: 'Sanctions exposure (OFAC)' },
    ],
  },
  {
    group: 'Economy',
    options: [
      { id: 'gdp_growth', label: 'Growth' },
      { id: 'inflation', label: 'Inflation' },
      { id: 'policy_rate', label: 'Policy rate' },
      { id: 'unemployment', label: 'Unemployment' },
      { id: 'debt', label: 'Debt % GDP' },
      { id: 'current_account', label: 'Current account' },
      { id: 'gdp_pc', label: 'GDP per capita' },
    ],
  },
  {
    group: 'People',
    options: [
      { id: 'life_expectancy', label: 'Life expectancy' },
      { id: 'internet', label: 'Internet users' },
      { id: 'urban', label: 'Urban population' },
      { id: 'hdi', label: 'Human development (UNDP)' },
    ],
  },
  {
    group: 'Security',
    options: [
      { id: 'military_gdp', label: 'Military spending' },
      { id: 'homicide', label: 'Homicide rate' },
    ],
  },
  {
    group: 'Governance',
    options: [
      { id: 'democracy', label: 'Electoral democracy (V-Dem)' },
      { id: 'press_freedom', label: 'Press freedom (RSF)' },
      { id: 'corruption', label: 'Corruption perceptions (TI)' },
      { id: 'regime', label: 'Political regime' },
    ],
  },
]

const INDICATORS: { id: IndId; label: string }[] = IND_GROUPS.flatMap((g) => g.options)

const DIVERGING = new Set<IndId>(['gdp_growth', 'current_account'])
const SEQ_FILLS = ['var(--map-seq-1)', 'var(--map-seq-2)', 'var(--map-seq-3)', 'var(--map-seq-4)', 'var(--map-seq-5)']
const DIV_FILLS = ['var(--map-div-neg2)', 'var(--map-div-neg1)', 'var(--map-div-mid)', 'var(--map-div-pos1)', 'var(--map-div-pos2)']
const NODATA = 'var(--map-nodata)'

const ADVISORY_TEXT: Record<number, string> = {
  1: 'Exercise normal precautions',
  2: 'Exercise increased caution',
  3: 'Reconsider travel',
  4: 'Do not travel',
}
const ADVISORY_FILL: Record<number, string> = {
  1: 'var(--status-good)',
  2: 'var(--status-warning)',
  3: 'var(--status-serious)',
  4: 'var(--status-critical)',
}
const ADVISORY_LEGEND: { fill: string; label: string }[] = [
  { fill: ADVISORY_FILL[1], label: '1 Normal precautions' },
  { fill: ADVISORY_FILL[2], label: '2 Increased caution' },
  { fill: ADVISORY_FILL[3], label: '3 Reconsider travel' },
  { fill: ADVISORY_FILL[4], label: '4 Do not travel' },
]

// ---- live events overlay ----

type Severity = 'low' | 'medium' | 'high'
type EventFamily = 'security' | 'natural' | 'infra'

const ALL_KINDS: EventKind[] = [
  'conflict', 'protest', 'earthquake', 'cyclone', 'flood', 'wildfire',
  'volcano', 'drought', 'tsunami', 'outage', 'outbreak', 'other',
]

const EVENT_KIND_FAMILY: Record<EventKind, EventFamily> = {
  conflict: 'security', protest: 'security',
  earthquake: 'natural', cyclone: 'natural', flood: 'natural', wildfire: 'natural',
  volcano: 'natural', drought: 'natural', tsunami: 'natural',
  outage: 'infra', outbreak: 'infra', other: 'infra',
}

const FAMILY_COLOR: Record<EventFamily, string> = {
  security: 'var(--ev-security)',
  natural: 'var(--ev-natural)',
  infra: 'var(--ev-infra)',
}

const FAMILY_LABEL: Record<EventFamily, string> = {
  security: 'Conflict & protest',
  natural: 'Natural hazards',
  infra: 'Outages & outbreaks',
}

const FAMILY_ORDER: EventFamily[] = ['security', 'natural', 'infra']

const KIND_LABEL: Record<EventKind, string> = {
  conflict: 'Conflict', protest: 'Protest', earthquake: 'Earthquake', cyclone: 'Storm',
  flood: 'Flood', wildfire: 'Wildfire', volcano: 'Volcano', drought: 'Drought',
  tsunami: 'Tsunami', outage: 'Outage', outbreak: 'Outbreak', other: 'Other',
}

const KIND_CHIPS: { label: string; kinds: EventKind[] }[] = [
  { label: 'Conflict', kinds: ['conflict'] },
  { label: 'Protest', kinds: ['protest'] },
  { label: 'Earthquakes', kinds: ['earthquake'] },
  { label: 'Storms', kinds: ['cyclone'] },
  { label: 'Floods', kinds: ['flood'] },
  { label: 'Wildfires', kinds: ['wildfire'] },
  { label: 'Volcanoes', kinds: ['volcano'] },
  { label: 'Drought', kinds: ['drought'] },
  { label: 'Outages', kinds: ['outage'] },
  { label: 'Outbreaks', kinds: ['outbreak'] },
  { label: 'Other', kinds: ['other', 'tsunami'] },
]

const SOURCE_LABEL: Record<string, string> = {
  gdelt: 'GDELT (news-derived, unverified)',
  usgs: 'USGS',
  gdacs: 'GDACS',
  eonet: 'NASA EONET',
  ioda: 'IODA',
  who: 'WHO',
}
const SOURCE_SHORT: Record<string, string> = {
  gdelt: 'GDELT', usgs: 'USGS', gdacs: 'GDACS', eonet: 'NASA EONET', ioda: 'IODA', who: 'WHO',
}

const SEVERITY_RADIUS: Record<Severity, number> = { low: 3, medium: 4.5, high: 6.5 }
const SEV_RANK: Record<Severity, number> = { high: 2, medium: 1, low: 0 }
const MAX_EVENTS = 2500

const REGIME_FILLS = ['var(--map-seq-1)', 'var(--map-seq-2)', 'var(--map-seq-4)', 'var(--map-seq-5)']
const REGIME_LABELS = ['Closed autocracy', 'Electoral autocracy', 'Electoral democracy', 'Liberal democracy']

type WorldGeo = GeoJSON.FeatureCollection<GeoJSON.Geometry, { iso2: string; iso3: string; name: string }>
const GEO = world as unknown as WorldGeo

type Bounds = [[number, number], [number, number]]

interface Rank { code: string; name: string; v: number }
interface SideItem { code: string; name: string; value: string }
interface SideGroup { label: string; items: SideItem[] }

/** Linear-interpolation quantile over an ascending array. */
function quantile(sorted: number[], p: number): number {
  if (sorted.length === 0) return 0
  if (sorted.length === 1) return sorted[0]
  const idx = p * (sorted.length - 1)
  const lo = Math.floor(idx)
  const hi = Math.ceil(idx)
  if (lo === hi) return sorted[lo]
  return sorted[lo] + (sorted[hi] - sorted[lo]) * (idx - lo)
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

function rangeLabel(lo: number, hi: number, units: string): string {
  if (lo === -Infinity) return `< ${fmtUnits(hi, units)}`
  if (hi === Infinity) return `> ${fmtUnits(lo, units)}`
  const a = fmtUnits(lo, units)
  const b = fmtUnits(hi, units)
  return a === b ? a : `${a} to ${b}`
}

function countRangeLabel(lo: number, hi: number): string {
  const a = Math.round(lo).toLocaleString('en-US')
  const b = Math.round(hi).toLocaleString('en-US')
  return a === b ? a : `${a} to ${b}`
}

function yearOf(date: string): string {
  return date ? date.slice(0, 4) : ''
}

/**
 * Assign every country a fill (class 1–5) and return legend ranges.
 *
 * Diverging (growth, current account): 5 classes centred on 0. t is the 80th
 * percentile of |value|; the midpoint band spans −b…b (b = 0.25 for growth,
 * 1 for current account). neg2 = below −t, pos2 = above +t, mirrored inward.
 *
 * Sequential: 5 quantile classes over the values present, so a 220% outlier
 * (Argentina's inflation) occupies the top class on its own instead of washing
 * out everyone else. Inflation values below 0 (deflation) fall in class 1.
 */
function classify(ind: EconomyInd, rows: EconomyRow[], units: string): {
  fillByIso: Map<string, string>
  legend: { fill: string; label: string }[]
} {
  const entries: { iso2: string; v: number }[] = []
  for (const r of rows) {
    const v = r.values[ind]?.value
    if (v != null && isFinite(v)) entries.push({ iso2: r.country.code, v })
  }
  const values = entries.map((e) => e.v)
  const isDiv = DIVERGING.has(ind)
  const fills = isDiv ? DIV_FILLS : SEQ_FILLS

  let bin: (v: number) => number
  let ranges: Array<[number, number]>

  if (isDiv) {
    const b = ind === 'current_account' ? 1 : 0.25
    const t = quantile(values.map((v) => Math.abs(v)).sort((a, z) => a - z), 0.8)
    bin = (v) => {
      if (v < -t) return 1
      if (v < -b) return 2
      if (v <= b) return 3
      if (v <= t) return 4
      return 5
    }
    ranges = [[-Infinity, -t], [-t, -b], [-b, b], [b, t], [t, Infinity]]
  } else {
    const sorted = [...values].sort((a, z) => a - z)
    const c1 = quantile(sorted, 0.2)
    const c2 = quantile(sorted, 0.4)
    const c3 = quantile(sorted, 0.6)
    const c4 = quantile(sorted, 0.8)
    const lo = sorted.length ? sorted[0] : 0
    const hi = sorted.length ? sorted[sorted.length - 1] : 0
    const deflate = ind === 'inflation'
    bin = (v) => {
      if (deflate && v < 0) return 1
      if (v <= c1) return 1
      if (v <= c2) return 2
      if (v <= c3) return 3
      if (v <= c4) return 4
      return 5
    }
    ranges = [[lo, c1], [c1, c2], [c2, c3], [c3, c4], [c4, hi]]
  }

  const fillByIso = new Map<string, string>()
  for (const e of entries) fillByIso.set(e.iso2, fills[bin(e.v) - 1])
  const legend = ranges.map(([lo, hi], i) => ({ fill: fills[i], label: rangeLabel(lo, hi, units) }))
  return { fillByIso, legend }
}

/** OFAC designations per country → 5 quantile classes on the sequential ramp. */
function classifySanctions(sanctions: Record<string, number>): {
  fillByIso: Map<string, string>
  legend: { fill: string; label: string }[]
} {
  const entries = Object.entries(sanctions)
    .map(([code, v]) => ({ code, v }))
    .filter((e) => isFinite(e.v))
  const values = entries.map((e) => e.v)
  const fillByIso = new Map<string, string>()
  if (values.length === 0) return { fillByIso, legend: [] }

  const sorted = [...values].sort((a, b) => a - b)
  const c1 = quantile(sorted, 0.2)
  const c2 = quantile(sorted, 0.4)
  const c3 = quantile(sorted, 0.6)
  const c4 = quantile(sorted, 0.8)
  const lo = sorted[0]
  const hi = sorted[sorted.length - 1]
  const bin = (v: number) => (v <= c1 ? 0 : v <= c2 ? 1 : v <= c3 ? 2 : v <= c4 ? 3 : 4)
  for (const e of entries) fillByIso.set(e.code, SEQ_FILLS[bin(e.v)])
  const ranges: Array<[number, number]> = [[lo, c1], [c1, c2], [c2, c3], [c3, c4], [c4, hi]]
  const legend = ranges.map(([a, b], i) => ({ fill: SEQ_FILLS[i], label: countRangeLabel(a, b) }))
  return { fillByIso, legend }
}

/** Political regime is categorical 0–3: colour as an ordered 4-step scale. */
function regimeClassify(rows: EconomyRow[]): {
  fillByIso: Map<string, string>
  legend: { fill: string; label: string }[]
} {
  const fillByIso = new Map<string, string>()
  for (const r of rows) {
    const v = r.values.regime?.value
    if (v != null && isFinite(v)) {
      fillByIso.set(r.country.code, REGIME_FILLS[Math.min(3, Math.max(0, Math.round(v)))])
    }
  }
  const legend = REGIME_FILLS.map((fill, i) => ({ fill, label: REGIME_LABELS[i] }))
  return { fillByIso, legend }
}

function regimeLabelOf(v: number | null | undefined): string {
  if (v == null || !isFinite(v)) return 'No data'
  return REGIME_LABELS[Math.min(3, Math.max(0, Math.round(v)))]
}

function sanctionTip(n: number | null | undefined): string {
  if (n == null || !isFinite(n)) return 'No data'
  const c = Math.round(n)
  return `${c.toLocaleString('en-US')} OFAC ${c === 1 ? 'designation' : 'designations'} linked to this country`
}

function advisoryFill(advisories: Record<string, TravelAdvisory>): Map<string, string> {
  const m = new Map<string, string>()
  for (const [code, a] of Object.entries(advisories)) m.set(code, ADVISORY_FILL[a.level])
  return m
}

function computeRankings(rows: EconomyRow[], ind: EconomyInd): { high: Rank[]; low: Rank[] } {
  const withV = rows
    .map((r) => ({ code: r.country.code, name: r.country.name, v: r.values[ind]?.value }))
    .filter((x): x is Rank => x.v != null && isFinite(x.v))
  const high = [...withV].sort((a, b) => b.v - a.v).slice(0, 5)
  const low = [...withV].sort((a, b) => a.v - b.v).slice(0, 5)
  return { high, low }
}

function computeSanctionsRankings(sanctions: Record<string, number>, byIso: Map<string, EconomyRow>): { high: Rank[]; low: Rank[] } {
  const name = (code: string) => byIso.get(code)?.country.name ?? code
  const arr: Rank[] = Object.entries(sanctions).map(([code, v]) => ({ code, name: name(code), v }))
  const high = [...arr].sort((a, b) => b.v - a.v).slice(0, 5)
  const low = [...arr].sort((a, b) => a.v - b.v).slice(0, 5)
  return { high, low }
}

function computeRegimeGroups(rows: EconomyRow[]): SideGroup[] {
  const liberal: Rank[] = []
  const closed: Rank[] = []
  for (const r of rows) {
    const v = r.values.regime?.value
    if (v == null || !isFinite(v)) continue
    const idx = Math.round(v)
    if (idx === 3) liberal.push({ code: r.country.code, name: r.country.name, v })
    else if (idx === 0) closed.push({ code: r.country.code, name: r.country.name, v })
  }
  const byName = (a: Rank, b: Rank) => a.name.localeCompare(b.name)
  const toItems = (rs: Rank[]) => rs.sort(byName).slice(0, 10).map((r) => ({ code: r.code, name: r.name, value: '' }))
  return [
    { label: 'Liberal democracies', items: toItems(liberal) },
    { label: 'Closed autocracies', items: toItems(closed) },
  ]
}

function computeRiskGroups(advisories: Record<string, TravelAdvisory>, byIso: Map<string, EconomyRow>): SideGroup[] {
  const name = (code: string) => byIso.get(code)?.country.name ?? code
  const l4: Rank[] = []
  const l3: Rank[] = []
  for (const [code, a] of Object.entries(advisories)) {
    if (a.level === 4) l4.push({ code, name: name(code), v: 4 })
    else if (a.level === 3) l3.push({ code, name: name(code), v: 3 })
  }
  const byName = (a: Rank, b: Rank) => a.name.localeCompare(b.name)
  return [
    { label: 'Do not travel', items: l4.sort(byName).map((r) => ({ code: r.code, name: r.name, value: `Level ${r.v}` })) },
    { label: 'Reconsider travel', items: l3.sort(byName).slice(0, 10).map((r) => ({ code: r.code, name: r.name, value: `Level ${r.v}` })) },
  ]
}

function clampPan(k: number, x: number, y: number, bounds: Bounds, w: number, h: number): { x: number; y: number } {
  const [[x0, y0], [x1, y1]] = bounds
  const m = 24
  const xMin = m - x1 * k
  const xMax = w - m - x0 * k
  const yMin = m - y1 * k
  const yMax = h - m - y0 * k
  return {
    x: xMin <= xMax ? Math.min(Math.max(x, xMin), xMax) : (w - (x0 + x1) * k) / 2,
    y: yMin <= yMax ? Math.min(Math.max(y, yMin), yMax) : (h - (y0 + y1) * k) / 2,
  }
}

function useSize(ref: RefObject<HTMLElement | null>): { w: number; h: number } {
  const [size, setSize] = useState({ w: 0, h: 0 })
  useEffect(() => {
    const el = ref.current
    if (!el) return
    // Content box (clientWidth includes padding; the side-list column is padding).
    const measure = () => {
      const cs = getComputedStyle(el)
      const padX = parseFloat(cs.paddingLeft) + parseFloat(cs.paddingRight)
      setSize({ w: Math.max(0, el.clientWidth - padX), h: el.clientHeight })
    }
    measure()
    const ro = new ResizeObserver(measure)
    ro.observe(el)
    return () => ro.disconnect()
  }, [ref])
  return size
}

interface MapCountry {
  key: string
  iso2: string
  name: string
  d: string
  fill: string
  clickable: boolean
  hasData: boolean
  value: number | null
  date: string
  level?: number
  advTitle?: string
  advLabel?: string
  regimeLabel?: string
}

const CountriesLayer = memo(function CountriesLayer({ countries, onHover, onClick }: {
  countries: MapCountry[]
  onHover: (c: MapCountry | null, e?: ReactMouseEvent) => void
  onClick: (c: MapCountry) => void
}) {
  return (
    <g>
      {countries.map((c) => (
        <path
          key={c.key}
          d={c.d}
          fill={c.fill}
          stroke="var(--map-border)"
          strokeWidth={0.5}
          className={c.clickable ? 'map-ctry' : undefined}
          onMouseEnter={(e) => onHover(c, e)}
          onMouseMove={(e) => onHover(c, e)}
          onMouseLeave={() => onHover(null)}
          onClick={() => onClick(c)}
        />
      ))}
    </g>
  )
})

// ---- events ----

interface EventPoint {
  id: string
  d: string
  fill: string
  fillOpacity?: number
  stroke: string
  strokeWidth: number
  dash?: string
  ev: GeoEvent
}

function shapeD(family: EventFamily, cx: number, cy: number, s: number): string {
  const x = cx
  const y = cy
  const h = s / 2
  if (family === 'security') return `M ${x} ${y - h} L ${x + h} ${y} L ${x} ${y + h} L ${x - h} ${y} Z`
  if (family === 'infra') return `M ${x - h} ${y - h} h ${s} v ${s} h ${-s} Z`
  const r = s
  return `M ${x - r} ${y} a ${r} ${r} 0 1 0 ${2 * r} 0 a ${r} ${r} 0 1 0 ${-2 * r} 0 Z`
}

function buildEventPoint(e: GeoEvent, x: number, y: number, k: number): EventPoint {
  const family = EVENT_KIND_FAMILY[e.kind]
  const s = SEVERITY_RADIUS[e.severity] / k
  const color = FAMILY_COLOR[family]
  const approx = e.approx === true
  return {
    id: e.id,
    d: shapeD(family, x, y, s),
    fill: approx ? 'none' : color,
    fillOpacity: approx ? undefined : 0.85,
    stroke: approx ? color : 'var(--panel)',
    strokeWidth: approx ? 1.5 : 1,
    dash: e.unverified ? '3 2' : undefined,
    ev: e,
  }
}

function bySeverityThenNewest(a: GeoEvent, b: GeoEvent): number {
  const d = SEV_RANK[b.severity] - SEV_RANK[a.severity]
  if (d !== 0) return d
  return new Date(b.time).getTime() - new Date(a.time).getTime()
}

function relAgo(iso: string): string {
  const a = fmtAgo(iso)
  return a === 'now' ? 'now' : `${a} ago`
}

function activeKindsFromParams(raw: unknown): Set<EventKind> {
  if (Array.isArray(raw)) {
    const s = new Set<EventKind>()
    for (const k of raw) if (ALL_KINDS.includes(k)) s.add(k)
    return s
  }
  return new Set(ALL_KINDS)
}

const EventsLayer = memo(function EventsLayer({ points, onHover, onClick }: {
  points: EventPoint[]
  onHover: (p: EventPoint | null, e?: ReactMouseEvent) => void
  onClick: (p: EventPoint, e: ReactMouseEvent) => void
}) {
  return (
    <g>
      {points.map((p) => (
        <path
          key={p.id}
          d={p.d}
          fill={p.fill}
          fillOpacity={p.fillOpacity}
          stroke={p.stroke}
          strokeWidth={p.strokeWidth}
          strokeDasharray={p.dash}
          className="map-event"
          onMouseEnter={(e) => onHover(p, e)}
          onMouseMove={(e) => onHover(p, e)}
          onMouseLeave={() => onHover(null)}
          onClick={(e) => onClick(p, e)}
        />
      ))}
    </g>
  )
})

function FamilyGlyph({ family }: { family: EventFamily }) {
  const color = FAMILY_COLOR[family]
  return (
    <svg className="map-glyph" width="10" height="10" viewBox="0 0 10 10" aria-hidden>
      {family === 'security' && <path d="M5 0 L10 5 L5 10 L0 5 Z" fill={color} />}
      {family === 'natural' && <circle cx="5" cy="5" r="5" fill={color} />}
      {family === 'infra' && <rect x="0" y="0" width="10" height="10" rx="1" fill={color} />}
    </svg>
  )
}

function SizeDot({ r }: { r: number }) {
  return (
    <svg className="map-glyph" width="14" height="14" viewBox="0 0 14 14" aria-hidden>
      <circle cx="7" cy="7" r={r} fill="var(--text-2)" />
    </svg>
  )
}

export default function MapPanel({ panel, setParams, width, onCountry }: PanelProps) {
  const ind: IndId = INDICATORS.some((i) => i.id === panel.params.ind) ? (panel.params.ind as IndId) : 'advisory'
  const selectedIso = (panel.params.country as string | undefined) ?? null
  const ev = (panel.params.ev as boolean | undefined) !== false
  const evWin: EventWindow = (panel.params.evWin as EventWindow) ?? '7d'
  const activeKinds = useMemo(() => activeKindsFromParams(panel.params.evKinds), [panel.params.evKinds])
  const worldQ = useWorldEconomies()
  const advQ = useAdvisories()
  const sanctionsQ = useSanctionsMap(ind === 'sanctions')
  const eventsQ = useEvents(evWin, [], ev)

  return (
    <div className="panel-col">
      <QueryView
        query={worldQ}
        loadingLabel="Loading world data"
        isEmpty={(d) => !d.rows?.length}
        empty={<Empty title="No economy data" hint="The World Bank source may be unavailable" />}
      >
        {(d) => {
          const body = (
            <MapBody
              d={d}
              advisories={advQ.data ?? {}}
              sanctions={sanctionsQ.data ?? {}}
              evFeed={eventsQ.data}
              ev={ev}
              evWin={evWin}
              activeKinds={activeKinds}
              ind={ind}
              selectedIso={selectedIso}
              setParams={setParams}
              width={width}
              onCountry={onCountry}
            />
          )
          if (ind === 'advisory') {
            if (advQ.data) return body
            if (advQ.error) return <ErrorState error={advQ.error} onRetry={() => advQ.refetch()} />
            return <Loading label="Loading travel advisories" />
          }
          if (ind === 'sanctions') {
            if (sanctionsQ.data) return body
            if (sanctionsQ.error) return <ErrorState error={sanctionsQ.error} onRetry={() => sanctionsQ.refetch()} />
            return <Loading label="Loading sanctions data" />
          }
          return body
        }}
      </QueryView>
    </div>
  )
}

function MapBody({ d, advisories, sanctions, evFeed, ev, evWin, activeKinds, ind, selectedIso, setParams, width, onCountry }: {
  d: WorldEconomies
  advisories: Record<string, TravelAdvisory>
  sanctions: Record<string, number>
  evFeed: EventFeed | undefined
  ev: boolean
  evWin: EventWindow
  activeKinds: Set<EventKind>
  ind: IndId
  selectedIso: string | null
  setParams: PanelProps['setParams']
  onCountry?: PanelProps['onCountry']
  width: number
}) {
  const isAdvisory = ind === 'advisory'
  const meta = d.indicators.find((i) => i.id === ind)
  const units = meta?.units ?? '%'
  const title = isAdvisory ? 'Travel risk' : (meta?.title ?? INDICATORS.find((i) => i.id === ind)?.label ?? ind)

  const byIso = useMemo(() => {
    const m = new Map<string, EconomyRow>()
    for (const r of d.rows) m.set(r.country.code, r)
    return m
  }, [d.rows])

  const { fillByIso, legend } = useMemo(() => {
    if (ind === 'advisory') return { fillByIso: advisoryFill(advisories), legend: ADVISORY_LEGEND }
    if (ind === 'sanctions') return classifySanctions(sanctions)
    if (ind === 'regime') return regimeClassify(d.rows)
    return classify(ind, d.rows, units)
  }, [advisories, ind, sanctions, d.rows, units])

  const year = useMemo(() => {
    if (ind === 'advisory') return 0
    let max = 0
    for (const r of d.rows) {
      const y = Number(r.values[ind]?.date?.slice(0, 4))
      if (Number.isFinite(y) && y > max) max = y
    }
    return max
  }, [d.rows, ind])

  const searchList = useMemo(
    () => d.rows.map((r) => ({ code: r.country.code, name: r.country.name })).sort((a, b) => a.name.localeCompare(b.name)),
    [d.rows],
  )

  const sideGroups = useMemo<SideGroup[]>(() => {
    if (ind === 'advisory') return computeRiskGroups(advisories, byIso)
    if (ind === 'sanctions') {
      const { high, low } = computeSanctionsRankings(sanctions, byIso)
      return [
        { label: 'Most designations', items: high.map((r) => ({ code: r.code, name: r.name, value: fmtNum(r.v, 0) })) },
        { label: 'Fewest designations', items: low.map((r) => ({ code: r.code, name: r.name, value: fmtNum(r.v, 0) })) },
      ]
    }
    if (ind === 'regime') return computeRegimeGroups(d.rows)
    const { high, low } = computeRankings(d.rows, ind)
    return [
      { label: 'Highest', items: high.map((r) => ({ code: r.code, name: r.name, value: fmtUnits(r.v, units) })) },
      { label: 'Lowest', items: low.map((r) => ({ code: r.code, name: r.name, value: fmtUnits(r.v, units) })) },
    ]
  }, [advisories, byIso, d.rows, ind, units, sanctions])

  const selectCountry = useCallback((code: string) => {
    setParams({ country: code })
    if (onCountry) onCountry(code)
    else useWorkspace.getState().showCountry(code)
  }, [setParams, onCountry])

  const toggleKinds = useCallback((kinds: EventKind[]) => {
    const next = new Set(activeKinds)
    const allOn = kinds.every((k) => activeKinds.has(k))
    for (const k of kinds) {
      if (allOn) next.delete(k)
      else next.add(k)
    }
    setParams({ evKinds: Array.from(next) })
  }, [activeKinds, setParams])

  const unavailable = useMemo(() => (evFeed ? evFeed.sources.filter((s) => !s.ok) : []), [evFeed])
  const unavailableNames = unavailable.map((s) => `${SOURCE_SHORT[s.name] ?? s.name} unavailable`).join(', ')
  const unavailableTitle = unavailable.map((s) => (s.error ? `${SOURCE_SHORT[s.name] ?? s.name}: ${s.error}` : SOURCE_SHORT[s.name] ?? s.name)).join('\n')

  const [search, setSearch] = useState('')
  const compact = width <= 640

  return (
    <>
      <Toolbar>
        <select className="map-select" aria-label="Indicator" value={ind} onChange={(e) => setParams({ ind: e.target.value })}>
          {IND_GROUPS.map((g) => (
            <optgroup key={g.group} label={g.group}>
              {g.options.map((o) => <option key={o.id} value={o.id}>{o.label}</option>)}
            </optgroup>
          ))}
        </select>
        <input
          type="search"
          className="map-search"
          list="map-countries"
          placeholder="Search country"
          aria-label="Search countries"
          value={search}
          onChange={(e) => {
            const v = e.target.value
            setSearch(v)
            const m = searchList.find((c) => c.name.toLowerCase() === v.trim().toLowerCase())
            if (m) {
              selectCountry(m.code)
              setSearch('')
            }
          }}
        />
        <datalist id="map-countries">
          {searchList.map((c) => <option key={c.code} value={c.name} />)}
        </datalist>
        <span className="toolbar-spacer" />
        <label className="map-ev-toggle" title="Overlay recent world events on the map">
          <input type="checkbox" checked={ev} onChange={() => setParams({ ev: !ev })} />
          Live events
        </label>
        <Segmented<EventWindow>
          value={evWin}
          label="Event time window"
          options={[
            { value: '24h', label: '24h' },
            { value: '7d', label: '7d' },
            { value: '30d', label: '30d' },
          ]}
          onChange={(v) => setParams({ evWin: v })}
        />
        {ev && (
          <span className="map-ev-health muted">
            {evFeed ? `${fmtNum(evFeed.events.length, 0)} events · ${evFeed.sources.length} sources` : 'Loading events…'}
            {unavailable.length > 0 && (
              <span className="map-ev-unavailable" title={unavailableTitle}>
                {' · '}{unavailableNames}
              </span>
            )}
          </span>
        )}
        {year > 0 && <span className="map-year muted">Data {year}</span>}
      </Toolbar>

      {ev && (
        <div className="map-chips-row">
          <div className={`map-chips${compact ? ' map-chips-scroll' : ''}`} role="group" aria-label="Event kinds">
            {KIND_CHIPS.map((chip) => {
              const on = chip.kinds.every((k) => activeKinds.has(k))
              return (
                <button
                  key={chip.label}
                  type="button"
                  className={`map-chip${on ? ' on' : ''}`}
                  aria-pressed={on}
                  onClick={() => toggleKinds(chip.kinds)}
                >
                  {chip.label}
                </button>
              )
            })}
          </div>
        </div>
      )}

      {d.partial && <div className="map-partial" role="status">Some figures are still loading</div>}
      <MapView
        ind={ind}
        title={title}
        units={units}
        advisories={advisories}
        sanctions={sanctions}
        byIso={byIso}
        fillByIso={fillByIso}
        legend={legend}
        selectedIso={selectedIso}
        selectCountry={selectCountry}
        sideGroups={sideGroups}
        showSide={width > 900}
        compact={compact}
        evFeed={evFeed}
        ev={ev}
        activeKinds={activeKinds}
      />
    </>
  )
}

function MapView({ ind, title, units, advisories, sanctions, byIso, fillByIso, legend, selectedIso, selectCountry, sideGroups, showSide, compact, evFeed, ev, activeKinds }: {
  ind: IndId
  title: string
  units: string
  advisories: Record<string, TravelAdvisory>
  sanctions: Record<string, number>
  byIso: Map<string, EconomyRow>
  fillByIso: Map<string, string>
  legend: { fill: string; label: string }[]
  selectedIso: string | null
  selectCountry: (code: string) => void
  sideGroups: SideGroup[]
  showSide: boolean
  compact: boolean
  evFeed: EventFeed | undefined
  ev: boolean
  activeKinds: Set<EventKind>
}) {
  const isAdvisory = ind === 'advisory'
  const containerRef = useRef<HTMLDivElement>(null)
  const { w, h } = useSize(containerRef)

  const proj = useMemo<GeoProjection | null>(() => {
    if (w < 2 || h < 2) return null
    return geoNaturalEarth1().fitSize([w, h], GEO)
  }, [w, h])

  const { countries, bounds } = useMemo(() => {
    if (!proj) return { countries: [] as MapCountry[], bounds: null as Bounds | null }
    const pathGen = geoPath(proj)
    const bounds = pathGen.bounds(GEO)
    const isRegime = ind === 'regime'
    const isSanctions = ind === 'sanctions'
    const countries = GEO.features.map((f, i) => {
      const iso2 = f.properties.iso2
      const row = byIso.get(iso2)
      const lv = isSanctions ? undefined : (row ? row.values[ind] : undefined)
      let v: number | null | undefined
      if (isAdvisory) v = undefined
      else if (isSanctions) v = sanctions[iso2]
      else v = lv?.value
      const hasData = isAdvisory ? !!advisories[iso2] : v != null && isFinite(v)
      const adv = isAdvisory ? advisories[iso2] : undefined
      const level = adv?.level
      return {
        key: String(i),
        iso2,
        name: f.properties.name,
        d: pathGen(f) ?? '',
        fill: isAdvisory ? (level ? ADVISORY_FILL[level] : NODATA) : hasData ? (fillByIso.get(iso2) ?? NODATA) : NODATA,
        clickable: isAdvisory ? !!adv : isSanctions ? hasData : !!row,
        hasData,
        value: isAdvisory ? level ?? null : hasData ? (v as number) : null,
        date: isAdvisory ? (adv?.updated ?? '') : hasData ? (lv?.date ?? '') : '',
        level,
        advTitle: adv?.title,
        advLabel: level ? ADVISORY_TEXT[level] : undefined,
        regimeLabel: isRegime && hasData ? regimeLabelOf(v) : undefined,
      }
    })
    return { countries, bounds }
  }, [proj, byIso, fillByIso, ind, isAdvisory, advisories, sanctions])

  const pathByIso = useMemo(() => {
    const m = new Map<string, string>()
    for (const c of countries) if (c.iso2) m.set(c.iso2, c.d)
    return m
  }, [countries])

  const [t, setT] = useState({ k: 1, x: 0, y: 0 })
  const [hover, setHover] = useState<{ c: MapCountry; x: number; y: number } | null>(null)
  const [evHover, setEvHover] = useState<{ p: EventPoint; x: number; y: number } | null>(null)

  const zoomBy = useCallback((factor: number, cx?: number, cy?: number) => {
    setT((prev) => {
      const k = Math.min(8, Math.max(1, prev.k * factor))
      const px = cx ?? w / 2
      const py = cy ?? h / 2
      const wx = (px - prev.x) / prev.k
      const wy = (py - prev.y) / prev.k
      const raw = { x: px - wx * k, y: py - wy * k }
      return { k, ...(bounds ? clampPan(k, raw.x, raw.y, bounds, w, h) : raw) }
    })
  }, [w, h, bounds])

  const onWheel = useCallback((e: ReactWheelEvent) => {
    const rect = containerRef.current?.getBoundingClientRect()
    const px = e.clientX - (rect?.left ?? 0)
    const py = e.clientY - (rect?.top ?? 0)
    zoomBy(e.deltaY < 0 ? 1.25 : 0.8, px, py)
  }, [zoomBy])

  const movedRef = useRef(false)
  const dragRef = useRef<{ active: boolean; startX: number; startY: number; x0: number; y0: number; k: number } | null>(null)

  const onPointerDown = useCallback((e: ReactPointerEvent) => {
    if (e.button !== 0) return
    movedRef.current = false
    dragRef.current = { active: true, startX: e.clientX, startY: e.clientY, x0: t.x, y0: t.y, k: t.k }
  }, [t.x, t.y, t.k])

  const onPointerMove = useCallback((e: ReactPointerEvent) => {
    const d = dragRef.current
    if (!d?.active) return
    const dx = e.clientX - d.startX
    const dy = e.clientY - d.startY
    if (!movedRef.current) {
      if (Math.hypot(dx, dy) < 4) return
      movedRef.current = true
    }
    const next = bounds ? clampPan(d.k, d.x0 + dx, d.y0 + dy, bounds, w, h) : { x: d.x0 + dx, y: d.y0 + dy }
    setT((p) => ({ ...p, x: next.x, y: next.y }))
  }, [bounds, w, h])

  const onPointerEnd = useCallback(() => { dragRef.current = null }, [])

  const handleHover = useCallback((c: MapCountry | null, e?: ReactMouseEvent) => {
    if (!c || !e) {
      setHover(null)
      return
    }
    const rect = containerRef.current?.getBoundingClientRect()
    setHover({ c, x: e.clientX - (rect?.left ?? 0), y: e.clientY - (rect?.top ?? 0) })
  }, [])

  const handleEventHover = useCallback((p: EventPoint | null, e?: ReactMouseEvent) => {
    if (!p || !e) {
      setEvHover(null)
      return
    }
    const rect = containerRef.current?.getBoundingClientRect()
    setEvHover({ p, x: e.clientX - (rect?.left ?? 0), y: e.clientY - (rect?.top ?? 0) })
  }, [])

  const handleClick = useCallback((c: MapCountry) => {
    if (movedRef.current) return
    if (c.clickable) selectCountry(c.iso2)
  }, [selectCountry])

  const handleEventClick = useCallback((p: EventPoint, e: ReactMouseEvent) => {
    if (movedRef.current) return
    if (e.shiftKey) {
      if (p.ev.country) selectCountry(p.ev.country)
      return
    }
    if (p.ev.url) window.open(p.ev.url, '_blank', 'noopener,noreferrer')
  }, [selectCountry])

  const visibleEvents = useMemo(() => {
    if (!ev || !evFeed) return []
    return [...evFeed.events].filter((e) => activeKinds.has(e.kind)).sort(bySeverityThenNewest).slice(0, MAX_EVENTS)
  }, [ev, evFeed, activeKinds])

  const points = useMemo(() => {
    if (!proj) return []
    const out: EventPoint[] = []
    for (const e of visibleEvents) {
      const p = proj([e.lon, e.lat])
      if (!p || !isFinite(p[0]) || !isFinite(p[1])) continue
      out.push(buildEventPoint(e, p[0], p[1], t.k))
    }
    return out
  }, [proj, visibleEvents, t.k])

  const selectedD = selectedIso ? pathByIso.get(selectedIso) : undefined

  return (
    <div className={`map-fill${compact ? ' map-narrow' : ''}${showSide && sideGroups.length > 0 ? ' map-with-side' : ''}`} ref={containerRef}>
      <svg
        className="map-svg"
        role="img"
        aria-label={`World map: ${title}`}
        onWheel={onWheel}
        onPointerDown={onPointerDown}
        onPointerMove={onPointerMove}
        onPointerUp={onPointerEnd}
        onPointerCancel={onPointerEnd}
        onPointerLeave={onPointerEnd}
      >
        <g transform={`translate(${t.x},${t.y}) scale(${t.k})`}>
          <CountriesLayer countries={countries} onHover={handleHover} onClick={handleClick} />
          {selectedD && <path d={selectedD} fill="none" stroke="var(--cmd)" strokeWidth={2} className="map-selected" />}
          {hover && <path d={hover.c.d} fill="none" stroke="var(--cmd)" strokeWidth={1.5} className="map-hover" />}
          <EventsLayer points={points} onHover={handleEventHover} onClick={handleEventClick} />
        </g>
      </svg>

      <div className="map-legend-stack">
        <div className="map-legend map-legend-choro">
          <div className="map-legend-title muted">{title}</div>
          <div className="map-legend-row">
            {legend.map((l, i) => (
              <span key={i} className="map-legend-item">
                <span className="map-swatch" style={{ backgroundColor: l.fill }} aria-hidden />
                <span className="map-legend-range num">{l.label}</span>
              </span>
            ))}
            <span className="map-legend-item">
              <span className="map-swatch map-swatch-nodata" aria-hidden />
              <span className="map-legend-range">No data</span>
            </span>
          </div>
        </div>
        {ev && (
          <div className="map-legend map-legend-events">
            <div className="map-legend-title muted">Events</div>
            <div className="map-legend-row">
              {FAMILY_ORDER.map((f) => (
                <span key={f} className="map-legend-item">
                  <FamilyGlyph family={f} />
                  <span className="map-legend-range">{FAMILY_LABEL[f]}</span>
                </span>
              ))}
            </div>
            <div className="map-legend-row">
              <span className="map-legend-item"><SizeDot r={3} /><span className="map-legend-range">Low</span></span>
              <span className="map-legend-item"><SizeDot r={4.5} /><span className="map-legend-range">Medium</span></span>
              <span className="map-legend-item"><SizeDot r={6.5} /><span className="map-legend-range">High</span></span>
            </div>
            <div className="map-legend-note">Hollow = approximate location</div>
            <div className="map-legend-note">Dashed = unverified news signal</div>
          </div>
        )}
      </div>

      {showSide && sideGroups.length > 0 && (
        <div className="map-side">
          {sideGroups.map((g) => (
            <div className="map-side-group" key={g.label}>
              <div className="map-side-label">{g.label}</div>
              {g.items.map((r) => (
                <button key={r.code} type="button" className="map-side-item" title={`Open ${r.name}`} onClick={() => selectCountry(r.code)}>
                  <span className="map-side-name">{r.name}</span>
                  <span className="map-side-val num">{r.value}</span>
                </button>
              ))}
            </div>
          ))}
        </div>
      )}

      <div className="map-zoom" role="group" aria-label="Zoom map">
        <button type="button" className="map-zoom-btn" aria-label="Zoom in" onClick={() => zoomBy(1.25)}><Plus size={14} /></button>
        <button type="button" className="map-zoom-btn" aria-label="Zoom out" onClick={() => zoomBy(0.8)}><Minus size={14} /></button>
        <button type="button" className="map-zoom-btn" aria-label="Reset view" onClick={() => setT({ k: 1, x: 0, y: 0 })}><RotateCcw size={14} /></button>
      </div>

      {hover && (
        <div
          className="map-tooltip"
          style={{
            left: Math.max(6, Math.min(hover.x + 12, w - 196)),
            top: Math.max(6, Math.min(hover.y + 14, h - 96)),
          }}
        >
          <div className="map-tip-name">{hover.c.name}</div>
          {hover.c.level ? (
            <>
              <div className="map-tip-value num">Level {hover.c.level} · {hover.c.advLabel}</div>
              {hover.c.advTitle && <div className="map-tip-title">{hover.c.advTitle}</div>}
            </>
          ) : (
            <>
              <div className="map-tip-title">{title}</div>
              {hover.c.hasData ? (
                ind === 'regime' ? (
                  <div className="map-tip-value">{hover.c.regimeLabel}{hover.c.date ? <span className="muted"> {yearOf(hover.c.date)}</span> : null}</div>
                ) : ind === 'sanctions' ? (
                  <div className="map-tip-value">{sanctionTip(hover.c.value)}</div>
                ) : (
                  <div className="map-tip-value num">
                    {fmtUnits(hover.c.value, units)}
                    {hover.c.date ? <span className="muted"> {yearOf(hover.c.date)}</span> : null}
                  </div>
                )
              ) : (
                <div className="map-tip-value muted">No data</div>
              )}
            </>
          )}
          {hover.c.clickable && <div className="map-tip-hint">{hover.c.level ? 'Click for full dossier' : 'Click for full economy'}</div>}
        </div>
      )}

      {evHover && (
        <div
          className="map-tooltip"
          style={{
            left: Math.max(6, Math.min(evHover.x + 12, w - 196)),
            top: Math.max(6, Math.min(evHover.y + 14, h - 96)),
          }}
        >
          <div className="map-tip-name">{KIND_LABEL[evHover.p.ev.kind]}</div>
          <div className="map-tip-title">{evHover.p.ev.title}</div>
          <div className="map-tip-value muted">{relAgo(evHover.p.ev.time)} · {fmtDate(evHover.p.ev.time)}</div>
          {evHover.p.ev.magnitude != null && <div className="map-tip-value num">Magnitude {fmtNum(evHover.p.ev.magnitude, 1)}</div>}
          <div className="map-tip-title">{SOURCE_LABEL[evHover.p.ev.source] ?? evHover.p.ev.source}</div>
          {evHover.p.ev.approx && <div className="map-tip-hint">Approximate location</div>}
          {(evHover.p.ev.url || evHover.p.ev.country) && (
            <div className="map-tip-hint">Click to open source{evHover.p.ev.country ? ' · shift+click for country' : ''}</div>
          )}
        </div>
      )}
    </div>
  )
}
