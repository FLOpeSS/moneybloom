// Full-page world map: the map on the left, the selected country's economy on
// the right (stacked on phones). State lives in the URL — /map/BR?ind=inflation
// — so views are shareable and Back/Forward work. The page reuses the MAP and
// CTRY panels with synthetic panel state instead of duplicating them.
import { Globe2 } from 'lucide-react'
import { useCallback, useLayoutEffect, useMemo, useRef, useState } from 'react'
import { useCountries } from '../api/client'
import { Empty } from '../components/States'
import CountryPanel from '../panels/CountryPanel'
import MapPanel from '../panels/MapPanel'
import type { PanelProps } from '../panels/registry'
import { mapHref, navigate, type Route } from '../shell/router'
import { useWorkspace, type FnCode, type OpenOpts, type PanelState } from '../state/workspace'

function useWidth() {
  const ref = useRef<HTMLDivElement>(null)
  const [w, setW] = useState(800)
  useLayoutEffect(() => {
    if (!ref.current) return
    const ro = new ResizeObserver(([e]) => setW(Math.round(e.contentRect.width)))
    ro.observe(ref.current)
    return () => ro.disconnect()
  }, [])
  return [ref, w] as const
}

/** Leave the map for the terminal and open a function there (e.g. a USD/BRL chart). */
function openInTerminal(fn: FnCode, symbol: string | null, opts?: OpenOpts) {
  navigate('/')
  useWorkspace.getState().open(fn, symbol, { newPanel: true, ...opts })
}

/** The map page opens on travel risk — the most useful first view for country intelligence. */
const DEFAULT_LAYER = 'advisory'

export default function MapPage({ route }: { route: Extract<Route, { page: 'map' }> }) {
  const [mapRef, mapW] = useWidth()
  const [detailRef, detailW] = useWidth()
  // Dossier-local settings (selected tab, selected indicator per tab…). The
  // country itself lives in the URL.
  const [ctryParams, setCtryParams] = useState<Record<string, unknown>>({})
  // Map-local settings other than layer/country (events on/off, window, kinds).
  const [mapParams, setMapParams] = useState<Record<string, unknown>>({})
  const countries = useCountries()
  const ind = route.ind ?? DEFAULT_LAYER
  const country = route.country
  const countryName = countries.data?.find((c) => c.code === country)?.name

  const go = useCallback(
    (code: string | null, nextInd: string | null) => navigate(mapHref(code, nextInd === DEFAULT_LAYER ? null : nextInd), { replace: true }),
    [],
  )

  const mapPanel = useMemo<PanelState>(
    () => ({ id: 'page-map', fn: 'MAP', symbol: null, group: null, params: { ...mapParams, ind, country } }),
    [ind, country, mapParams],
  )
  const ctryPanel = useMemo<PanelState>(
    () => ({ id: 'page-ctry', fn: 'CTRY', symbol: null, group: null, params: { ...ctryParams, country } }),
    [country, ctryParams],
  )

  const mapProps: PanelProps = {
    panel: mapPanel,
    focused: true,
    width: mapW,
    setSymbol: () => {},
    setParams: (p) => {
      const { ind: nextInd, country: nextCountry, ...rest } = p
      if (typeof nextInd === 'string') go(country, nextInd)
      if (typeof nextCountry === 'string') go(nextCountry, ind)
      if (Object.keys(rest).length) setMapParams((prev) => ({ ...prev, ...rest }))
    },
    open: openInTerminal,
    onCountry: (code) => go(code, ind),
  }
  const ctryProps: PanelProps = {
    panel: ctryPanel,
    focused: false,
    width: detailW,
    setSymbol: () => {},
    setParams: (p) => {
      const { country: next, ...rest } = p
      if (typeof next === 'string') go(next, ind)
      if (Object.keys(rest).length) setCtryParams((prev) => ({ ...prev, ...rest }))
    },
    open: openInTerminal,
  }

  return (
    <main className="mappage">
      <section className="pf mappage-map" aria-label="World map">
        <header className="pf-head">
          <Globe2 size={14} aria-hidden className="mappage-icon" />
          <span className="pf-title"><span className="pf-fn">Click a country to open its dossier</span></span>
        </header>
        <div className="panel-body" ref={mapRef}>
          <MapPanel {...mapProps} />
        </div>
      </section>

      <section className="pf mappage-detail" aria-label={countryName ? `${countryName} dossier` : 'Country dossier'}>
        <header className="pf-head">
          <span className="pf-code">CTRY</span>
          <span className="pf-title">
            {country && <strong>{country}</strong>}
            <span className="pf-fn">{countryName ?? 'Country dossier'}</span>
          </span>
          {country && (
            <button className="btn mappage-open" onClick={() => openInTerminal('CTRY', null, { params: { country } })} title="Open this country as a panel in the terminal">
              Open in terminal
            </button>
          )}
        </header>
        <div className="panel-body" ref={detailRef}>
          {country ? (
            <CountryPanel key={country} {...ctryProps} />
          ) : (
            <Empty title="No country selected" hint="Click a country on the map, or search for one above the map, to open its dossier: overview, live situation, people, security and economy." />
          )}
        </div>
      </section>
    </main>
  )
}
