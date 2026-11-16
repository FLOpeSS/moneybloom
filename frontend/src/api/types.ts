// Wire types — mirror of backend/internal/market/types.go. Change both together.

export type AssetClass = 'stock' | 'etf' | 'index' | 'crypto' | 'fx'
export type Range = '1d' | '5d' | '1m' | '6m' | 'ytd' | '1y' | '5y' | 'max'
export const RANGES: Range[] = ['1d', '5d', '1m', '6m', 'ytd', '1y', '5y', 'max']

export interface Quote {
  symbol: string
  name: string
  class: AssetClass
  price: number
  change: number
  changePct: number // percent: 0.36 means +0.36%
  prevClose?: number
  open?: number
  high?: number
  low?: number
  volume?: number
  bid?: number
  ask?: number
  marketCap?: number
  currency?: string
  marketState?: 'pre' | 'regular' | 'post' | 'closed'
  time: string
  source: string
}

export interface Candle {
  t: number // unix seconds
  o: number
  h: number
  l: number
  c: number
  v?: number
}

export interface Chart {
  symbol: string
  range: Range
  interval: string
  prevClose?: number
  candles: Candle[]
  source: string
}

export interface SearchResult {
  symbol: string
  name: string
  class: AssetClass
  exchange?: string
  source: string
}

export interface NewsItem {
  id: string
  title: string
  url: string
  publisher: string
  summary?: string
  symbols?: string[]
  published: string
  source: string
}

export interface KeyValue {
  label: string
  value: string
}

export interface Profile {
  symbol: string
  name: string
  description: string
  sector?: string
  industry?: string
  exchange?: string
  website?: string
  employees?: number
  country?: string
  keyStats?: KeyValue[]
  source: string
}

export interface StmtRow {
  label: string
  values: (number | null)[]
}

export interface Statement {
  kind: 'income' | 'balance' | 'cashflow' | 'ratios'
  title: string
  periods: string[]
  rows: StmtRow[]
}

export interface Financials {
  symbol: string
  frequency: 'annual' | 'quarterly'
  statements: Statement[]
  source: string
}

export interface Movers {
  gainers: Quote[]
  losers: Quote[]
  mostActive: Quote[]
  asOf?: string
  source: string
}

export interface Filing {
  form: string
  filed: string
  reportDate?: string
  description?: string
  url: string
  accession: string
}

export interface MacroPoint {
  date: string
  value: number
}

export interface MacroSeries {
  id: string
  title: string
  units?: string
  points: MacroPoint[]
  source: string
}

export interface CurvePoint {
  tenor: string
  months: number
  yield: number
}

export interface YieldCurve {
  date: string
  points: CurvePoint[]
  source: string
}

export interface FXRates {
  base: string
  date: string
  rates: Record<string, number>
  prev?: Record<string, number>
  source: string
}

export interface CryptoAsset {
  id: string
  symbol: string
  name: string
  price: number
  changePct: number
  marketCap: number
  volume: number
  rank: number
  image?: string
  sparkline?: number[]
}

export interface EarningsEvent {
  symbol: string
  name: string
  date: string
  time?: 'pre' | 'post' | ''
  epsForecast?: number
  marketCap?: number
}

export interface MarketStatus {
  state: 'pre' | 'regular' | 'post' | 'closed'
  label: string
  countdown: string
  source: string
}

export interface ProviderHealth {
  name: string
  ok: boolean
  lastOk?: string
  lastError?: string
  lastErrorAt?: string
  latencyMs: number
  calls: number
  errors: number
  coolingOff: boolean
}

export interface Health {
  uptimeSec: number
  cacheEntries: number
  providers: ProviderHealth[]
}

// ---- economies (mirror of market.Country etc.) ----

export interface Country {
  code: string // ISO2; "XM" = euro area
  iso3?: string
  name: string
  region?: string
  income?: string
  capital?: string
  currency?: string // ISO 4217
  etf?: string // US-listed country ETF
}

export interface IndicatorMeta {
  id: string // 'gdp' | 'gdp_growth' | 'gdp_pc' | 'inflation' | 'unemployment' | 'policy_rate' | 'debt' | 'current_account' | 'exports' | 'reserves' | 'population'
  title: string
  units: string // '%', '% of GDP', 'US$', 'people', 'years', 'index', 'per km²', 'km²', 'per 100k', '0–1', '0–100', 'regime'
  freq: 'annual' | 'monthly'
  category: 'economy' | 'people' | 'security' | 'governance'
}

export interface Indicator extends IndicatorMeta {
  points: MacroPoint[] // date 'YYYY' (annual) or 'YYYY-MM' (monthly), ascending
  source: string
}

export interface CountryEconomy {
  country: Country
  indicators: Indicator[]
  fetchedAt?: string
}

export interface LatestValue {
  value: number
  date: string
}

export interface EconomyRow {
  country: Country
  values: Record<string, LatestValue>
}

export interface WorldEconomies {
  indicators: IndicatorMeta[]
  rows: EconomyRow[]
  /** some columns failed to load; the server retries within minutes */
  partial?: boolean
  fetchedAt?: string
}

export interface Currency {
  code: string
  name: string
}

// ---- country intelligence (mirror of market.CountryProfile etc.) ----

export interface CountryRef {
  code: string
  name: string
}

export interface CountryProfile {
  code: string
  name: string
  officialName?: string
  summary?: string
  wikipediaUrl?: string
  flagUrl?: string // SVG on Wikimedia Commons
  capital?: string
  headOfState?: string
  headOfGovernment?: string
  government?: string
  population?: number
  areaKm2?: number
  languages?: string[]
  currencies?: string[]
  callingCode?: string
  tld?: string
  drivingSide?: 'left' | 'right' | string
  timeZones?: string[]
  borders?: CountryRef[]
  memberships?: string[]
  lat?: number
  lon?: number
  // politics
  legislature?: string
  rulingParties?: string[]
  lastElection?: Election
  nextElection?: Election
  source: string
  fetchedAt?: string
}

export interface TravelAdvisory {
  code: string
  level: 1 | 2 | 3 | 4
  title: string
  summary?: string
  url: string
  updated?: string
  source: string
}

export interface Hazard {
  kind: 'earthquake' | 'flood' | 'cyclone' | 'drought' | 'volcano' | 'wildfire' | 'tsunami' | 'other'
  title: string
  alert?: 'green' | 'orange' | 'red'
  magnitude?: number
  time: string
  url?: string
  lat?: number
  lon?: number
  source: string
}

export interface CountryAlerts {
  advisory?: TravelAdvisory
  hazards: Hazard[]
  fetchedAt?: string
}

// ---- live situation map, sanctions, air traffic, status, search ----

export type EventKind =
  | 'conflict' | 'protest' | 'earthquake' | 'cyclone' | 'flood' | 'wildfire'
  | 'volcano' | 'drought' | 'tsunami' | 'outage' | 'outbreak' | 'other'

export interface GeoEvent {
  id: string
  kind: EventKind
  title: string
  time: string
  lat: number
  lon: number
  country?: string // ISO2
  severity: 'low' | 'medium' | 'high'
  magnitude?: number
  url?: string
  source: string
  /** position is the country's representative point, not the exact place */
  approx?: boolean
  /** machine-coded, news-derived signal (GDELT) */
  unverified?: boolean
}

export interface SourceStatus {
  name: string
  ok: boolean
  count: number
  error?: string
}

export interface EventFeed {
  events: GeoEvent[]
  sources: SourceStatus[]
  fetchedAt: string
}

export interface SanctionEntry {
  id: number
  name: string
  type: 'entity' | 'individual' | 'vessel' | 'aircraft'
  programs: string[]
  remarks?: string
  countries?: string[]
}

export interface NameCount {
  name: string
  count: number
}

export interface CountrySanctions {
  country: string
  total: number
  entities: number
  individuals: number
  vessels: number
  aircraft: number
  programs: NameCount[]
  sample: SanctionEntry[]
  source: string
  fetchedAt?: string
}

export interface Aircraft {
  icao24: string
  callsign?: string
  origin: string
  lat: number
  lon: number
  altitudeM?: number
  velocityMs?: number
  heading?: number
  onGround?: boolean
}

export interface AirTraffic {
  country: string
  count: number
  byOrigin: NameCount[]
  aircraft: Aircraft[]
  source: string
  fetchedAt?: string
}

export interface Election {
  name: string
  date: string
  url?: string
}

export interface CountryStatus {
  code: string
  advisoryLevel?: number
  severeHazards: number
  conflict24h: number
  outageActive: boolean
  outbreaks30d: number
  fetchedAt: string
}

export interface SearchResults {
  query: string
  countries: CountryRef[]
  sanctions: SanctionEntry[]
  events: GeoEvent[]
  news: NewsItem[]
}

export type EventWindow = '24h' | '7d' | '30d'
