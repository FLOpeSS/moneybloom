// Full-page search across country intelligence: countries, sanctions, recent
// events and news. The query is debounced into the URL (/search?q=…) so results
// are shareable. ↑/↓ move through the flat result list, Enter opens the active
// item.
import { useEffect, useState, type KeyboardEvent, type ReactNode } from 'react'
import { useIntelSearch } from '../api/client'
import { Empty, ErrorState, Loading } from '../components/States'
import { fmtWhen } from '../lib/format'
import { linkProps, mapHref, navigate, searchHref, type Route } from '../shell/router'

const EXAMPLES = ['Rosneft', 'Sudan', 'cholera', 'Port of Odesa']

function useDebounced<T>(v: T, ms: number) {
  const [d, setD] = useState(v)
  useEffect(() => {
    const id = window.setTimeout(() => setD(v), ms)
    return () => window.clearTimeout(id)
  }, [v, ms])
  return d
}

interface Item {
  id: string
  kind: 'country' | 'sanction' | 'event' | 'news'
  label: string
  open: () => void
}

type Block =
  | { type: 'heading'; key: string; label: string; count: number }
  | { type: 'item'; key: string; index: number; node: ReactNode }

export default function SearchPage({ route }: { route: Extract<Route, { page: 'search' }> }) {
  const [draft, setDraft] = useState(route.q)
  const [cursor, setCursor] = useState(0)
  const debounced = useDebounced(draft, 300)
  const query = debounced.trim()
  const search = useIntelSearch(query)

  // Push the debounced query into the URL (replace, so typing doesn't spam history).
  useEffect(() => {
    navigate(searchHref(query), { replace: true })
  }, [query])

  // Keep the input in sync if the URL changes from elsewhere (e.g. the command line).
  useEffect(() => {
    if (route.q !== query) setDraft(route.q)
  }, [route.q]) // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => setCursor(0), [query])

  const items: Item[] = []
  const blocks: Block[] = []
  const push = (item: Item, node: ReactNode) => {
    blocks.push({ type: 'item', key: item.id, index: items.length, node })
    items.push(item)
  }

  const r = search.data
  if (r) {
    if (r.countries.length) {
      blocks.push({ type: 'heading', key: 'h-countries', label: 'Countries', count: r.countries.length })
      for (const c of r.countries) {
        push(
          { id: `c-${c.code}`, kind: 'country', label: c.name, open: () => navigate(mapHref(c.code)) },
          <a {...linkProps(mapHref(c.code))} className="srch-row" title={`Open ${c.name} dossier`}>
            <span className="srch-kind">Country</span>
            <span className="srch-title">{c.name}</span>
            <span className="srch-code">{c.code}</span>
          </a>,
        )
      }
    }

    if (r.sanctions.length) {
      blocks.push({ type: 'heading', key: 'h-sanctions', label: 'Sanctions designations', count: r.sanctions.length })
      for (const s of r.sanctions) {
        push(
          {
            id: `s-${s.id}`,
            kind: 'sanction',
            label: s.name,
            open: () => { if (s.countries?.length) navigate(mapHref(s.countries[0])) },
          },
          <div className="srch-row srch-row-sanction">
            <span className="srch-kind">Sanction</span>
            <div className="srch-main">
              <div className="srch-title">{s.name}</div>
              <div className="srch-sub muted">
                {s.type}
                {s.programs?.length ? ` · ${s.programs.join(', ')}` : ''}
              </div>
            </div>
            {s.countries?.length ? (
              <span className="srch-chips">
                {s.countries.map((code) => (
                  <a key={code} {...linkProps(mapHref(code))} className="srch-chip" title={`Open ${code} dossier`}>{code}</a>
                ))}
              </span>
            ) : null}
          </div>,
        )
      }
    }

    const weekAgo = Date.now() - 7 * 86400000
    const events = (r.events ?? []).filter((e) => new Date(e.time).getTime() >= weekAgo)
    if (events.length) {
      blocks.push({ type: 'heading', key: 'h-events', label: 'Events in the last 7 days', count: events.length })
      for (const e of events) {
        const href = e.url ?? (e.country ? mapHref(e.country) : null)
        push(
          { id: `e-${e.id}`, kind: 'event', label: e.title, open: () => { if (href) window.open(href, '_blank', 'noreferrer') } },
          href ? (
            <a href={href} target="_blank" rel="noreferrer" className="srch-row">
              <span className="srch-kind">Event</span>
              <span className="srch-title">{e.title}</span>
              <span className="srch-badge srch-badge-kind">{e.kind}</span>
              {e.unverified && <span className="srch-badge srch-badge-unverified">unverified</span>}
              <span className="srch-meta muted">{e.source} · {fmtWhen(e.time)}</span>
            </a>
          ) : (
            <div className="srch-row">
              <span className="srch-kind">Event</span>
              <span className="srch-title">{e.title}</span>
              <span className="srch-badge srch-badge-kind">{e.kind}</span>
              {e.unverified && <span className="srch-badge srch-badge-unverified">unverified</span>}
              <span className="srch-meta muted">{e.source} · {fmtWhen(e.time)}</span>
            </div>
          ),
        )
      }
    }

    if (r.news.length) {
      blocks.push({ type: 'heading', key: 'h-news', label: 'News', count: r.news.length })
      for (const n of r.news) {
        push(
          { id: `n-${n.id}`, kind: 'news', label: n.title, open: () => window.open(n.url, '_blank', 'noreferrer') },
          <a href={n.url} target="_blank" rel="noreferrer" className="srch-row">
            <span className="srch-kind">News</span>
            <span className="srch-title">{n.title}</span>
            <span className="srch-meta muted">{n.publisher} · {fmtWhen(n.published)}</span>
          </a>,
        )
      }
    }
  }

  const onKey = (e: KeyboardEvent<HTMLInputElement>) => {
    if (e.key === 'ArrowDown') { e.preventDefault(); setCursor((c) => Math.min(items.length - 1, c + 1)) }
    else if (e.key === 'ArrowUp') { e.preventDefault(); setCursor((c) => Math.max(0, c - 1)) }
    else if (e.key === 'Enter') { e.preventDefault(); items[cursor]?.open() }
    else if (e.key === 'Escape') { e.preventDefault(); e.currentTarget.blur() }
  }

  useEffect(() => {
    document.getElementById(`srch-item-${cursor}`)?.scrollIntoView({ block: 'nearest' })
  }, [cursor])

  const showLoading = search.isFetching && !search.data

  return (
    <main className="srch-page">
      <div className="srch-bar">
        <input
          className="srch-input"
          type="search"
          value={draft}
          placeholder="Search countries, sanctions, events and news"
          aria-label="Search"
          role="combobox"
          aria-expanded={items.length > 0}
          aria-activedescendant={items.length ? `srch-item-${cursor}` : undefined}
          spellCheck={false}
          autoComplete="off"
          onChange={(e) => setDraft(e.target.value)}
          onKeyDown={onKey}
        />
      </div>

      {query.length < 2 ? (
        <div className="srch-empty">
          <strong>Search everything</strong>
          <span className="srch-empty-hint">Try an entity, a country, a city or a topic.</span>
          <div className="srch-examples">
            {EXAMPLES.map((ex) => (
              <button key={ex} className="srch-example" type="button" onClick={() => setDraft(ex)}>{ex}</button>
            ))}
          </div>
        </div>
      ) : showLoading ? (
        <Loading label="Searching" />
      ) : search.error ? (
        <ErrorState error={search.error} onRetry={() => search.refetch()} />
      ) : search.data && items.length === 0 ? (
        <div className="srch-empty">
          <Empty title={`No results for “${query}”`} hint="Try a different name, country or topic" />
        </div>
      ) : search.data ? (
        <div className="srch-results">
          {blocks.map((b) =>
            b.type === 'heading' ? (
              <div key={b.key} className="srch-sec">
                <span className="srch-sec-title">{b.label}</span>
                <span className="srch-sec-count num">{b.count}</span>
              </div>
            ) : (
              <div
                key={b.key}
                id={`srch-item-${b.index}`}
                className={`srch-item${b.index === cursor ? ' active' : ''}`}
                onMouseEnter={() => setCursor(b.index)}
              >
                {b.node}
              </div>
            ),
          )}
        </div>
      ) : null}
    </main>
  )
}
