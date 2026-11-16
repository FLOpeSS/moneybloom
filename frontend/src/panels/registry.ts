import { lazy, type ComponentType, type LazyExoticComponent } from 'react'
import type { FnCode, OpenOpts, PanelState } from '../state/workspace'

/** Props every panel component receives. See ./README.md. */
export interface PanelProps {
  panel: PanelState
  focused: boolean
  /** current content width in px (for responsive columns) */
  width: number
  /** load a security in this panel (propagates to its link group) */
  setSymbol: (symbol: string) => void
  /** merge panel-local params (persisted) */
  setParams: (p: Record<string, unknown>) => void
  /** open another function, in this panel or a new one */
  open: (fn: FnCode, symbol: string | null, opts?: OpenOpts) => void
  /** optional: called when the user picks a country (MAP). The full-page map
   *  uses this to update its own view instead of opening a CTRY panel. */
  onCountry?: (code: string) => void
}

export interface FnDef {
  code: FnCode
  title: string
  /** one line shown in the command menu */
  blurb: string
  needsSymbol: boolean
  /** extra words that match in the command menu */
  keywords: string
  component: LazyExoticComponent<ComponentType<PanelProps>>
}

export const FUNCTIONS: FnDef[] = [
  { code: 'GP', title: 'Price chart', blurb: 'Candles, area or line chart with volume', needsSymbol: true, keywords: 'graph chart price history candles', component: lazy(() => import('./ChartPanel')) },
  { code: 'DES', title: 'Description', blurb: 'Company profile and key statistics', needsSymbol: true, keywords: 'profile company overview stats about', component: lazy(() => import('./DescriptionPanel')) },
  { code: 'N', title: 'News', blurb: 'Headlines for a security, or the whole market', needsSymbol: false, keywords: 'news headlines articles', component: lazy(() => import('./NewsPanel')) },
  { code: 'FA', title: 'Financials', blurb: 'Income statement, balance sheet, cash flow, ratios', needsSymbol: true, keywords: 'financial statements income balance cash flow ratios fundamentals', component: lazy(() => import('./FinancialsPanel')) },
  { code: 'FIL', title: 'SEC filings', blurb: '10-K, 10-Q, 8-K and other EDGAR filings', needsSymbol: true, keywords: 'sec edgar filings 10-k 10-q 8-k', component: lazy(() => import('./FilingsPanel')) },
  { code: 'W', title: 'Watchlist', blurb: 'Live quotes for your symbols', needsSymbol: false, keywords: 'watchlist monitor quotes portfolio', component: lazy(() => import('./WatchlistPanel')) },
  { code: 'MOV', title: 'Market movers', blurb: 'Top gainers, losers and most active', needsSymbol: false, keywords: 'movers gainers losers active', component: lazy(() => import('./MoversPanel')) },
  { code: 'CRY', title: 'Crypto', blurb: 'Top cryptocurrencies by market cap', needsSymbol: false, keywords: 'crypto bitcoin ethereum coins', component: lazy(() => import('./CryptoPanel')) },
  { code: 'FX', title: 'Currencies', blurb: '150+ currencies against any base; pick one to chart the pair', needsSymbol: false, keywords: 'fx forex currency currencies rates', component: lazy(() => import('./FXPanel')) },
  { code: 'ECO', title: 'Economics', blurb: 'Macro series from FRED: rates, inflation, jobs', needsSymbol: false, keywords: 'economy macro fred cpi gdp unemployment rates inflation', component: lazy(() => import('./MacroPanel')) },
  { code: 'WE', title: 'World economies', blurb: 'Compare countries: growth, inflation, rates, debt', needsSymbol: false, keywords: 'world economies countries compare gdp inflation macro global', component: lazy(() => import('./WorldEconomiesPanel')) },
  { code: 'CTRY', title: 'Country dossier', blurb: 'One country: profile, travel risk, disasters, news, people, security, economy', needsSymbol: false, keywords: 'country dossier osint intelligence profile nation economy', component: lazy(() => import('./CountryPanel')) },
  { code: 'MAP', title: 'World map', blurb: 'Countries shaded by travel risk, growth, inflation… click one for its dossier', needsSymbol: false, keywords: 'map world globe countries choropleth geography', component: lazy(() => import('./MapPanel')) },
  { code: 'YC', title: 'Yield curve', blurb: 'US Treasury par yield curve', needsSymbol: false, keywords: 'yield curve treasury bonds rates', component: lazy(() => import('./YieldCurvePanel')) },
  { code: 'EVT', title: 'Earnings calendar', blurb: 'Who reports earnings, by day', needsSymbol: false, keywords: 'earnings calendar events reports', component: lazy(() => import('./EarningsPanel')) },
  { code: 'HELP', title: 'Help', blurb: 'Commands and keyboard shortcuts', needsSymbol: false, keywords: 'help shortcuts keys commands', component: lazy(() => import('./HelpPanel')) },
]

export const FN_BY_CODE = Object.fromEntries(FUNCTIONS.map((f) => [f.code, f])) as Record<FnCode, FnDef>
