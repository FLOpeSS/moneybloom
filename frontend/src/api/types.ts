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
