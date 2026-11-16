// The command line: the fastest path to anything. Accepts
//   AAPL            load a security in the focused panel
//   AAPL GP         open a function for a security
//   FA | news       open a function (by code or by words)
// Shift+Enter runs in a new panel. Suggestions merge functions, live symbol
// search and actions; ↑/↓ to pick.
import { useEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react'
import { useCountries, useSearch } from '../api/client'
import type { Country, SearchResult } from '../api/types'
import { FN_BY_CODE, FUNCTIONS, type FnDef } from '../panels/registry'
import { needsSymbol, useWorkspace, type FnCode } from '../state/workspace'
import { compareHref, getRoute, mapHref, navigate, searchHref } from './router'
import { toggleTheme } from './theme'

interface Item {
  id: string
  kind: 'fn' | 'sym' | 'action'
  primary: string
  secondary: string
  tag?: string
  run: (newPanel: boolean) => void
}

const CODES = new Set(FUNCTIONS.map((f) => f.code))
const isCode = (t: string) => CODES.has(t as FnCode)
const looksLikeTicker = (t: string) => /^[A-Z0-9.^=-]{1,12}$/.test(t)

function useDebounced<T>(v: T, ms: number) {
  const [d, setD] = useState(v)
  useEffect(() => {
    const id = window.setTimeout(() => setD(v), ms)
    return () => window.clearTimeout(id)
  }, [v, ms])
  return d
}

export function CommandLine() {
  const inputRef = useRef<HTMLInputElement>(null)
  const [text, setText] = useState('')
  const [open, setOpen] = useState(false)
  const [cursor, setCursor] = useState(0)

  const ws = useWorkspace
  const focusedPanel = useWorkspace((s) => (s.focusedId ? s.panels[s.focusedId] : null))
  const recent = useWorkspace((s) => s.recentSymbols)

  // "USD/BRL" and "USD BRL"-style pairs are written canonically as "USD-BRL".
  const tokens = text
    .trim()
    .toUpperCase()
    .replace(/^([A-Z]{3})\s*\/\s*([A-Z]{3})\b/, '$1-$2')
    .split(/\s+/)
    .filter(Boolean)
  const first = tokens[0] ?? ''
  const symbolQuery = tokens.length === 1 && !isCode(first) ? text.trim() : tokens.length >= 2 && !isCode(first) ? tokens[0] : ''
  const search = useSearch(useDebounced(symbolQuery.replace('/', '-'), 90))
  const countries = useCountries()

  // Global shortcuts that focus the command line.
  useEffect(() => {
    const onKey = (e: globalThis.KeyboardEvent) => {
      const tgt = e.target as HTMLElement
      const typing = tgt.tagName === 'INPUT' || tgt.tagName === 'TEXTAREA' || tgt.isContentEditable
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault()
        inputRef.current?.focus()
        inputRef.current?.select()
      } else if (!typing && e.key === '/') {
        e.preventDefault()
        inputRef.current?.focus()
      } else if (!typing && !e.ctrlKey && !e.metaKey && !e.altKey && /^[a-zA-Z]$/.test(e.key) && tgt === document.body) {
        // Start typing anywhere to command.
        inputRef.current?.focus()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])

  const items = useMemo<Item[]>(() => {
    const out: Item[] = []
    const s = ws.getState()
    const focusSym = focusedPanel?.symbol ?? null

    const openCountry = (c: Country) => (newPanel: boolean) => {
      const r = getRoute()
      // On the map page a country is selected on the map; elsewhere it opens a CTRY panel.
      if (r.page === 'map') navigate(mapHref(c.code, r.ind), { replace: true })
      else s.open('CTRY', null, { newPanel, params: { country: c.code } })
    }
    const countryList = countries.data ?? []
    const countryByCode = (code: string) => countryList.find((c) => c.code === code)

    const runFn = (fn: FnDef, sym: string | null) => (newPanel: boolean) => {
      // "BR CTRY" → country economy for Brazil
      if (fn.code === 'CTRY' && sym) {
        const c = countryByCode(sym)
        if (c) return openCountry(c)(newPanel)
      }
      s.open(fn.code, fn.needsSymbol ? (sym ?? focusSym) : (fn.code === 'N' ? sym : null), { newPanel })
    }

    const loadSym = (sym: string) => (newPanel: boolean) => {
      const st = ws.getState()
      const fp = st.focusedId ? st.panels[st.focusedId] : null
      if (!newPanel && fp && needsSymbol(fp.fn)) st.setSymbol(fp.id, sym)
      else if (!newPanel && fp && fp.fn === 'W') {
        // Picking from a watchlist panel: drive its link group.
        st.setSymbol(fp.id, sym)
      } else st.open('GP', sym, { newPanel: true })
    }

    // 1) SYMBOL FN-prefix → functions for that symbol
    if (tokens.length >= 2 && !isCode(first)) {
      const fnPrefix = tokens[1]
      FUNCTIONS.filter((f) => f.code.startsWith(fnPrefix) || f.title.toUpperCase().startsWith(fnPrefix)).forEach((f) =>
        out.push({ id: `fn-${f.code}-${first}`, kind: 'fn', primary: `${first} ${f.code}`, secondary: f.title, tag: 'Function', run: runFn(f, first) }),
      )
    }

    // 2) bare function codes / words
    if (tokens.length === 1 || tokens.length === 0) {
      const t = first
      FUNCTIONS.filter((f) =>
        !t ? false : f.code === t || f.code.startsWith(t) || f.title.toUpperCase().includes(t) || f.keywords.toUpperCase().includes(t),
      )
        .slice(0, 5)
        .forEach((f) =>
          out.push({
            id: `fn-${f.code}`, kind: 'fn', primary: f.code, tag: 'Function',
            secondary: f.needsSymbol && focusSym ? `${f.title} · ${focusSym}` : f.title,
            run: runFn(f, null),
          }),
        )
    }

    // 3a) countries by name or ISO code → country economy
    if (tokens.length === 1 && first.length >= 2 && !isCode(first)) {
      const q = first.toLowerCase()
      countryList
        .filter((c) => c.code.toLowerCase() === q || (q.length >= 3 && c.name.toLowerCase().includes(q)))
        .slice(0, 3)
        .forEach((c) =>
          out.push({ id: `ctry-${c.code}`, kind: 'fn', primary: `${c.code} CTRY`, secondary: `${c.name} dossier`, tag: 'Country', run: openCountry(c) }),
        )
    }

    // 3b) symbol search results
    if (symbolQuery) {
      const results: SearchResult[] = search.data ?? []
      results.slice(0, 8).forEach((r) =>
        out.push({ id: `sym-${r.symbol}-${r.class}`, kind: 'sym', primary: r.symbol, secondary: r.name, tag: r.exchange || r.class, run: loadSym(r.symbol) }),
      )
      // Typed ticker not in results yet — still allow it.
      if (tokens.length === 1 && looksLikeTicker(first) && !results.some((r) => r.symbol === first)) {
        out.push({ id: `sym-raw-${first}`, kind: 'sym', primary: first, secondary: 'Load this ticker', tag: '', run: loadSym(first) })
      }
      if (tokens.length === 1 && looksLikeTicker(first)) {
        out.push({
          id: `act-add-${first}`, kind: 'action', primary: `Add ${first} to watchlist`, secondary: s.watchlists[s.activeWatchlist]?.name ?? '', tag: 'Action',
          run: () => s.addToWatchlist(first),
        })
      }
    }

    // 4) empty input → recents + actions
    if (!tokens.length) {
      recent.slice(0, 6).forEach((sym) =>
        out.push({ id: `recent-${sym}`, kind: 'sym', primary: sym, secondary: 'Recent', tag: '', run: loadSym(sym) }),
      )
      out.push({ id: 'act-help', kind: 'action', primary: 'HELP', secondary: 'Commands and shortcuts', tag: 'Action', run: (np) => s.open('HELP', null, { newPanel: np || true }) })
    }
    if (tokens.length === 1 && first.length >= 2 && ('MAP'.startsWith(first) || 'WORLD'.startsWith(first))) {
      out.push({ id: 'act-mappage', kind: 'action', primary: 'Open the world map page', secondary: 'Full-screen map; click a country for its dossier', tag: 'Page', run: () => navigate('/map') })
    }
    // "compare BR AR MX" → compare page
    if (tokens[0] === 'COMPARE' || tokens[0] === 'CMP') {
      const codes = tokens.slice(1).filter((t) => countryByCode(t)).slice(0, 4)
      out.unshift({ id: 'act-compare', kind: 'action', primary: codes.length ? `Compare ${codes.join(', ')}` : 'Compare countries', secondary: 'Side-by-side country comparison', tag: 'Page', run: () => navigate(compareHref(codes)) })
    }
    // Any free text (2+ chars) can be searched across sanctions, events, news and countries.
    if (text.trim().length >= 2) {
      out.push({ id: 'act-search', kind: 'action', primary: `Search everything for “${text.trim()}”`, secondary: 'Sanctions, events, news, countries', tag: 'Page', run: () => navigate(searchHref(text.trim())) })
    }
    if (tokens.length === 1 && 'THEME'.startsWith(first) && first.length >= 2) {
      out.push({ id: 'act-theme', kind: 'action', primary: 'Toggle light / dark theme', secondary: '', tag: 'Action', run: () => toggleTheme() })
    }
    if (tokens.length === 1 && 'RESET'.startsWith(first) && first.length >= 3) {
      out.push({ id: 'act-reset', kind: 'action', primary: 'Reset layout', secondary: 'Restore the default panels', tag: 'Action', run: () => s.resetLayout() })
    }
    // Terminal commands typed on another page switch back to the terminal first.
    const stay = new Set(['act-mappage', 'act-theme', 'act-compare', 'act-search'])
    return out.map((it) =>
      it.id.startsWith('ctry-') || stay.has(it.id)
        ? it
        : { ...it, run: (np: boolean) => { if (getRoute().page !== 'terminal') navigate('/'); it.run(np) } },
    )
  }, [text, search.data, focusedPanel, recent, countries.data]) // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => setCursor(0), [text])

  function execute(newPanel: boolean) {
    const item = items[cursor]
    if (item) item.run(newPanel)
    else if (tokens.length) {
      // Fallback parse: [SYM] [FN]
      if (getRoute().page !== 'terminal') navigate('/')
      const s = ws.getState()
      if (isCode(first)) s.open(first as FnCode, FN_BY_CODE[first as FnCode].needsSymbol ? (focusedPanel?.symbol ?? null) : null, { newPanel })
      else if (tokens[1] && isCode(tokens[1])) s.open(tokens[1] as FnCode, first, { newPanel })
      else if (looksLikeTicker(first)) s.open('GP', first, { newPanel })
    }
    setText('')
    setOpen(false)
    inputRef.current?.blur()
    // Return focus to the focused panel for immediate keyboard use.
    requestAnimationFrame(() => {
      const id = ws.getState().focusedId
      ;(document.querySelector(`[data-panel-id="${id}"] .panel-body`) as HTMLElement | null)?.focus()
    })
  }

  function onKey(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key === 'ArrowDown') { e.preventDefault(); setOpen(true); setCursor((c) => Math.min(items.length - 1, c + 1)) }
    else if (e.key === 'ArrowUp') { e.preventDefault(); setCursor((c) => Math.max(0, c - 1)) }
    else if (e.key === 'Enter') { e.preventDefault(); execute(e.shiftKey) }
    else if (e.key === 'Escape') { e.preventDefault(); setText(''); setOpen(false); inputRef.current?.blur() }
    else if (e.key === 'Tab' && items[cursor]) {
      // Tab completes the highlighted suggestion's text.
      e.preventDefault()
      setText(items[cursor].kind === 'action' ? text : items[cursor].primary + ' ')
    }
  }

  const showList = open && items.length > 0
  const activeId = showList ? `cmd-opt-${cursor}` : undefined

  return (
    <div className="cmd">
      <span className="cmd-prompt" aria-hidden>›</span>
      <input
        ref={inputRef}
        className="cmd-input"
        value={text}
        placeholder={focusedPanel?.symbol ? `${focusedPanel.symbol} — type a ticker or function (Ctrl K)` : 'Type a ticker or function  (Ctrl K)'}
        spellCheck={false}
        autoComplete="off"
        role="combobox"
        aria-label="Command line"
        aria-expanded={showList}
        aria-controls="cmd-list"
        aria-activedescendant={activeId}
        onChange={(e) => { setText(e.target.value); setOpen(true) }}
        onFocus={() => setOpen(true)}
        onBlur={() => window.setTimeout(() => setOpen(false), 120)}
        onKeyDown={onKey}
      />
      {search.isFetching && symbolQuery && <span className="cmd-spinner" aria-hidden />}
      {showList && (
        <ul id="cmd-list" className="cmd-list" role="listbox" aria-label="Suggestions">
          {items.map((it, i) => (
            <li
              key={it.id}
              id={`cmd-opt-${i}`}
              role="option"
              aria-selected={i === cursor}
              className={`cmd-item cmd-${it.kind}${i === cursor ? ' active' : ''}`}
              onMouseDown={(e) => { e.preventDefault(); setCursor(i); it.run(e.shiftKey); setText(''); setOpen(false); inputRef.current?.blur() }}
              onMouseEnter={() => setCursor(i)}
            >
              <span className="cmd-primary">{it.primary}</span>
              <span className="cmd-secondary">{it.secondary}</span>
              {it.tag && <span className="cmd-tag">{it.tag}</span>}
            </li>
          ))}
          <li className="cmd-foot" aria-hidden>
            <span><kbd>⏎</kbd> open</span><span><kbd>⇧⏎</kbd> new panel</span><span><kbd>Tab</kbd> complete</span><span><kbd>Esc</kbd> close</span>
          </li>
        </ul>
      )}
    </div>
  )
}
