// Minimal client-side router (History API, no dependency).
//   /             → the terminal workspace
//   /map          → full-page world map
//   /map/BR       → world map with Brazil selected (deep link)
//   ?ind=inflation on /map selects the indicator
// The Go server and Vite both serve index.html for unknown paths, so deep
// links survive a reload.
import { useSyncExternalStore } from 'react'

export type Route =
  | { page: 'terminal' }
  | { page: 'map'; country: string | null; ind: string | null }
  | { page: 'compare'; countries: string[] }
  | { page: 'search'; q: string }

const EVENT = 'mb:navigate'

function parse(): Route {
  const path = window.location.pathname.replace(/\/+$/, '')
  const params = new URLSearchParams(window.location.search)
  if (path === '/compare') {
    const countries = (params.get('c') ?? '').split(',').map((c) => c.trim().toUpperCase()).filter((c) => /^[A-Z]{2}$/.test(c)).slice(0, 4)
    return { page: 'compare', countries }
  }
  if (path === '/search') return { page: 'search', q: params.get('q') ?? '' }
  const m = path.match(/^\/map(?:\/([A-Za-z]{2}))?$/)
  if (m) {
    const q = new URLSearchParams(window.location.search)
    return { page: 'map', country: m[1]?.toUpperCase() ?? null, ind: q.get('ind') }
  }
  return { page: 'terminal' }
}

let current = parse()
let currentKey = window.location.pathname + window.location.search

function refresh() {
  const key = window.location.pathname + window.location.search
  if (key !== currentKey) {
    currentKey = key
    current = parse()
  }
}

/** Navigate within the app. `replace` swaps the history entry (no new Back step). */
export function navigate(to: string, opts?: { replace?: boolean }) {
  if (to === window.location.pathname + window.location.search) return
  if (opts?.replace) window.history.replaceState(null, '', to)
  else window.history.pushState(null, '', to)
  window.dispatchEvent(new Event(EVENT))
}

/** Build a map-page URL. */
export function mapHref(country?: string | null, ind?: string | null) {
  const q = ind ? `?ind=${encodeURIComponent(ind)}` : ''
  return `/map${country ? `/${country}` : ''}${q}`
}

function subscribe(cb: () => void) {
  const on = () => {
    refresh()
    cb()
  }
  window.addEventListener('popstate', on)
  window.addEventListener(EVENT, on)
  return () => {
    window.removeEventListener('popstate', on)
    window.removeEventListener(EVENT, on)
  }
}

export function useRoute(): Route {
  return useSyncExternalStore(subscribe, () => current)
}

export const getRoute = () => current

/** Props for an <a> that navigates in-app on plain left click. */
export function linkProps(to: string) {
  return {
    href: to,
    onClick: (e: React.MouseEvent<HTMLAnchorElement>) => {
      if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return // let the browser open a new tab
      e.preventDefault()
      navigate(to)
    },
  }
}

/** /compare?c=BR,AR,MX */
export const compareHref = (codes: string[]) => `/compare${codes.length ? `?c=${codes.join(',')}` : ''}`

/** /search?q=… */
export const searchHref = (q: string) => `/search${q ? `?q=${encodeURIComponent(q)}` : ''}`
