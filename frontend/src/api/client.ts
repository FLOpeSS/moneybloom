import { useQuery, type UseQueryOptions } from '@tanstack/react-query'
import type {
  AirTraffic, Chart, Country, CountryAlerts, CountryEconomy, CountryProfile, CountrySanctions, CountryStatus, EventFeed, EventWindow,
  SanctionEntry, SearchResults, TravelAdvisory, CryptoAsset, Currency, WorldEconomies, EarningsEvent, Filing, Financials, FXRates, Health, MacroSeries,
  MarketStatus, Movers, NewsItem, Profile, Quote, Range, SearchResult, YieldCurve,
} from './types'

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

export async function api<T>(path: string, signal?: AbortSignal): Promise<T> {
  const res = await fetch(path, { signal, headers: { Accept: 'application/json' } })
  if (!res.ok) {
    let msg = `Request failed (${res.status})`
    try {
      const body = await res.json()
      if (body?.error) msg = body.error
    } catch {
      /* keep default */
    }
    throw new ApiError(res.status, msg)
  }
  return res.json() as Promise<T>
}

const enc = encodeURIComponent

type Opts<T> = Omit<UseQueryOptions<T, ApiError>, 'queryKey' | 'queryFn'>

function q<T>(key: unknown[], path: string | null, opts?: Opts<T>) {
  return useQuery<T, ApiError>({
    queryKey: key,
    queryFn: ({ signal }) => api<T>(path!, signal),
    enabled: path !== null && (opts?.enabled ?? true),
    retry: (n, err) => err.status !== 404 && err.status !== 400 && err.status !== 501 && n < 2,
    ...opts,
  })
}

// Hooks — one per endpoint. Pass null/'' symbol to disable.
export const useQuotes = (symbols: string[], opts?: Opts<Quote[]>) =>
  q<Quote[]>(['quotes', symbols.join(',')], symbols.length ? `/api/quotes?symbols=${enc(symbols.join(','))}` : null, { staleTime: 2_000, ...opts })

export const useChart = (symbol: string | null, range: Range) =>
  q<Chart>(['chart', symbol, range], symbol ? `/api/chart/${enc(symbol)}?range=${range}` : null, {
    staleTime: range === '1d' || range === '5d' ? 30_000 : 10 * 60_000,
    refetchInterval: range === '1d' ? 60_000 : false,
  })

export const useSearch = (query: string) =>
  q<SearchResult[]>(['search', query.toLowerCase()], query.trim() ? `/api/search?q=${enc(query.trim())}&limit=10` : null, {
    staleTime: 60 * 60_000,
    placeholderData: (prev) => prev,
  })

export const useNews = (symbol: string | null, limit = 40) =>
  q<NewsItem[]>(['news', symbol ?? '', limit], `/api/news?symbol=${enc(symbol ?? '')}&limit=${limit}`, {
    staleTime: 60_000,
    refetchInterval: 120_000,
  })

export const useProfile = (symbol: string | null) =>
  q<Profile>(['profile', symbol], symbol ? `/api/profile/${enc(symbol)}` : null, { staleTime: 6 * 3600_000 })

export const useFinancials = (symbol: string | null, freq: 'annual' | 'quarterly') =>
  q<Financials>(['fin', symbol, freq], symbol ? `/api/financials/${enc(symbol)}?freq=${freq}` : null, { staleTime: 6 * 3600_000 })

export const useFilings = (symbol: string | null) =>
  q<Filing[]>(['filings', symbol], symbol ? `/api/filings/${enc(symbol)}?limit=60` : null, { staleTime: 15 * 60_000 })

export const useMovers = () =>
  q<Movers>(['movers'], '/api/movers', { staleTime: 20_000, refetchInterval: 30_000 })

export const useMacro = (id: string | null, from?: string) =>
  q<MacroSeries>(['macro', id, from ?? ''], id ? `/api/macro/${enc(id)}${from ? `?from=${from}` : ''}` : null, { staleTime: 3600_000 })

export const useYieldCurve = () =>
  q<YieldCurve>(['yieldcurve'], '/api/yieldcurve', { staleTime: 3600_000 })

export const useFX = (base: string) =>
  q<FXRates>(['fx', base], `/api/fx?base=${enc(base)}`, { staleTime: 5 * 60_000 })

export const useCrypto = (limit = 50, vs = 'usd') =>
  q<CryptoAsset[]>(['crypto', vs, limit], `/api/crypto?vs=${vs}&limit=${limit}`, { staleTime: 20_000, refetchInterval: 30_000 })

export const useCryptoChart = (id: string | null, days: number) =>
  q<Chart>(['cchart', id, days], id ? `/api/crypto/${enc(id)}/chart?days=${days}` : null, { staleTime: 60_000 })

export const useEarnings = (date: string) =>
  q<EarningsEvent[]>(['earnings', date], `/api/earnings?date=${date}`, { staleTime: 30 * 60_000 })

export const useMarketStatus = () =>
  q<MarketStatus>(['status'], '/api/status', { staleTime: 30_000, refetchInterval: 30_000 })

export const useHealth = () =>
  q<Health>(['health'], '/api/health', { staleTime: 5_000, refetchInterval: 10_000 })

export const useCurrencies = () =>
  q<Currency[]>(['currencies'], '/api/fx/currencies', { staleTime: Infinity })

export const useCountries = () =>
  q<Country[]>(['countries'], '/api/economy/countries', { staleTime: 24 * 3600_000 })

export const useCountryEconomy = (code: string | null) =>
  q<CountryEconomy>(['economy', code], code ? `/api/economy/country/${enc(code)}` : null, { staleTime: 6 * 3600_000 })

export const useWorldEconomies = () =>
  q<WorldEconomies>(['world'], '/api/economy/world', { staleTime: 6 * 3600_000 })

export const useCountryProfile = (code: string | null) =>
  q<CountryProfile>(['intel-profile', code], code ? `/api/intel/${enc(code)}/profile` : null, { staleTime: 24 * 3600_000 })

export const useCountryAlerts = (code: string | null) =>
  q<CountryAlerts>(['intel-alerts', code], code ? `/api/intel/${enc(code)}/alerts` : null, { staleTime: 10 * 60_000, refetchInterval: 15 * 60_000 })

export const useCountryNews = (code: string | null, limit = 30, local = false) =>
  q<NewsItem[]>(['intel-news', code, limit, local], code ? `/api/intel/${enc(code)}/news?limit=${limit}${local ? '&local=1' : ''}` : null, { staleTime: 5 * 60_000, refetchInterval: 10 * 60_000 })

export const useAdvisories = () =>
  q<Record<string, TravelAdvisory>>(['intel-advisories'], '/api/intel/advisories', { staleTime: 6 * 3600_000 })

/** Every located event (map overlay). kinds empty = all kinds. */
export const useEvents = (since: EventWindow, kinds: string[] = [], enabled = true) =>
  q<EventFeed>(['events', since, kinds.join(',')], enabled ? `/api/intel/events?since=${since}${kinds.length ? `&kinds=${enc(kinds.join(','))}` : ''}` : null, { staleTime: 2 * 60_000, refetchInterval: 5 * 60_000 })

export const useCountryEvents = (code: string | null, since: EventWindow = '30d') =>
  q<EventFeed>(['country-events', code, since], code ? `/api/intel/${enc(code)}/events?since=${since}` : null, { staleTime: 2 * 60_000, refetchInterval: 5 * 60_000 })

export const useCountrySanctions = (code: string | null) =>
  q<CountrySanctions>(['sanctions', code], code ? `/api/intel/${enc(code)}/sanctions` : null, { staleTime: 6 * 3600_000 })

export const useSanctionsMap = (enabled = true) =>
  q<Record<string, number>>(['sanctions-map'], enabled ? '/api/intel/sanctions/map' : null, { staleTime: 6 * 3600_000 })

export const useSanctionsSearch = (query: string) =>
  q<SanctionEntry[]>(['sanctions-search', query.toLowerCase()], query.trim().length >= 2 ? `/api/intel/sanctions/search?q=${enc(query.trim())}` : null, { staleTime: 3600_000 })

/** Live aircraft over a country — only fetch when the user asks (rate-limited source). */
export const useAirTraffic = (code: string | null, enabled: boolean) =>
  q<AirTraffic>(['air', code], code && enabled ? `/api/intel/${enc(code)}/air` : null, { staleTime: 60_000, refetchInterval: enabled ? 90_000 : false })

export const useCountryStatuses = (codes: string[]) =>
  q<CountryStatus[]>(['status', codes.join(',')], codes.length ? `/api/intel/status?codes=${enc(codes.join(','))}` : null, { staleTime: 60_000, refetchInterval: 5 * 60_000 })

export const useIntelSearch = (query: string) =>
  q<SearchResults>(['intel-search', query.toLowerCase()], query.trim().length >= 2 ? `/api/intel/search?q=${enc(query.trim())}` : null, { staleTime: 5 * 60_000 })
