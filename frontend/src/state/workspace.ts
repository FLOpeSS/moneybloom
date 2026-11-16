// Workspace state: which panels are open, what each shows, how they are laid
// out, which one has focus, plus watchlists. Persisted to localStorage.
import { create } from 'zustand'
import { persist } from 'zustand/middleware'

export type FnCode =
  | 'W' | 'GP' | 'DES' | 'N' | 'FA' | 'FIL' | 'MOV' | 'CRY' | 'FX' | 'ECO' | 'YC' | 'EVT' | 'WE' | 'CTRY' | 'MAP' | 'HELP'

/** Panels in the same link group follow each other's security. */
export type LinkGroup = 'amber' | 'cyan' | 'violet' | 'rose'
export const LINK_GROUPS: LinkGroup[] = ['amber', 'cyan', 'violet', 'rose']

export interface PanelState {
  id: string
  fn: FnCode
  symbol: string | null
  group: LinkGroup | null
  params: Record<string, unknown>
}

export interface OpenOpts {
  newPanel?: boolean
  /** initial panel-local params, e.g. { country: 'BR' } for CTRY */
  params?: Record<string, unknown>
}

export interface Watchlist {
  name: string
  symbols: string[]
}

interface WorkspaceState {
  panels: Record<string, PanelState>
  /** columns of rows of panel ids */
  layout: string[][]
  focusedId: string | null
  maximizedId: string | null
  watchlists: Watchlist[]
  activeWatchlist: number
  recentSymbols: string[]

  focus: (id: string) => void
  cycleFocus: (dir: 1 | -1) => void
  setFn: (id: string, fn: FnCode, symbol?: string | null) => void
  setSymbol: (id: string, symbol: string) => void
  setParams: (id: string, params: Record<string, unknown>) => void
  setGroup: (id: string, group: LinkGroup | null) => void
  open: (fn: FnCode, symbol: string | null, opts?: OpenOpts) => void
  close: (id: string) => void
  toggleMaximize: (id?: string) => void
  /** show a country's economy: updates an open CTRY panel, else opens one */
  showCountry: (code: string) => void
  resetLayout: () => void

  addToWatchlist: (symbol: string, list?: number) => void
  removeFromWatchlist: (symbol: string, list?: number) => void
  moveInWatchlist: (symbol: string, delta: -1 | 1, list?: number) => void
  setActiveWatchlist: (i: number) => void
  createWatchlist: (name: string) => void
}

let n = 0
const uid = () => `p${Date.now().toString(36)}${(n++).toString(36)}`

const SYMBOL_FNS: FnCode[] = ['GP', 'DES', 'N', 'FA', 'FIL']
export const needsSymbol = (fn: FnCode) => SYMBOL_FNS.includes(fn)

function defaultWorkspace() {
  const mk = (fn: FnCode, symbol: string | null, group: LinkGroup | null): PanelState => ({
    id: uid(), fn, symbol, group, params: {},
  })
  const w = mk('W', null, 'amber')
  const gp = mk('GP', 'AAPL', 'amber')
  const des = mk('DES', 'AAPL', 'amber')
  const news = mk('N', 'AAPL', 'amber')
  const mov = mk('MOV', null, null)
  const panels = Object.fromEntries([w, gp, des, news, mov].map((p) => [p.id, p]))
  return {
    panels,
    layout: [[w.id, mov.id], [gp.id, news.id], [des.id]],
    focusedId: gp.id,
    maximizedId: null,
  }
}

const DEFAULT_WATCHLISTS: Watchlist[] = [
  { name: 'Core', symbols: ['SPY', 'QQQ', 'DIA', 'IWM', 'AAPL', 'MSFT', 'NVDA', 'AMZN', 'GOOGL', 'META', 'TSLA', 'JPM', 'TLT', 'GLD', 'BTC-USD', 'ETH-USD'] },
]

export const useWorkspace = create<WorkspaceState>()(
  persist(
    (set, get) => ({
      ...defaultWorkspace(),
      watchlists: DEFAULT_WATCHLISTS,
      activeWatchlist: 0,
      recentSymbols: [],

      focus: (id) => set({ focusedId: id }),

      cycleFocus: (dir) => {
        const order = get().layout.flat()
        if (!order.length) return
        const i = order.indexOf(get().focusedId ?? '')
        const next = order[(i + dir + order.length) % order.length]
        set({ focusedId: next, maximizedId: get().maximizedId ? next : null })
      },

      setFn: (id, fn, symbol) =>
        set((s) => {
          const p = s.panels[id]
          if (!p) return s
          const sym = symbol !== undefined ? symbol : p.symbol
          return { panels: { ...s.panels, [id]: { ...p, fn, symbol: sym, params: fn === p.fn ? p.params : {} } } }
        }),

      setSymbol: (id, symbol) =>
        set((s) => {
          const p = s.panels[id]
          if (!p) return s
          const panels = { ...s.panels, [id]: { ...p, symbol } }
          if (p.group) {
            for (const other of Object.values(s.panels)) {
              if (other.id !== id && other.group === p.group && needsSymbol(other.fn)) {
                panels[other.id] = { ...other, symbol }
              }
            }
          }
          const recentSymbols = [symbol, ...s.recentSymbols.filter((x) => x !== symbol)].slice(0, 12)
          return { panels, recentSymbols }
        }),

      setParams: (id, params) =>
        set((s) => {
          const p = s.panels[id]
          if (!p) return s
          return { panels: { ...s.panels, [id]: { ...p, params: { ...p.params, ...params } } } }
        }),

      setGroup: (id, group) =>
        set((s) => {
          const p = s.panels[id]
          if (!p) return s
          return { panels: { ...s.panels, [id]: { ...p, group } } }
        }),

      open: (fn, symbol, opts) => {
        const s = get()
        const focused = s.focusedId ? s.panels[s.focusedId] : null
        if (focused && !opts?.newPanel) {
          get().setFn(focused.id, fn, symbol ?? (needsSymbol(fn) ? focused.symbol : null))
          if (opts?.params) get().setParams(focused.id, opts.params)
          if (symbol && needsSymbol(fn)) get().setSymbol(focused.id, symbol)
          return
        }
        const p: PanelState = { id: uid(), fn, symbol, group: focused?.group ?? null, params: opts?.params ?? {} }
        const layout = s.layout.map((c) => [...c])
        if (layout.length < 3 && layout.every((c) => c.length >= 2)) layout.push([p.id])
        else {
          let best = 0
          layout.forEach((c, i) => { if (c.length < layout[best].length) best = i })
          if (!layout.length) layout.push([])
          layout[best].push(p.id)
        }
        set({ panels: { ...s.panels, [p.id]: p }, layout, focusedId: p.id, maximizedId: null })
        if (symbol) get().setSymbol(p.id, symbol)
      },

      close: (id) =>
        set((s) => {
          const panels = { ...s.panels }
          delete panels[id]
          const layout = s.layout.map((c) => c.filter((x) => x !== id)).filter((c) => c.length)
          const order = layout.flat()
          return {
            panels,
            layout,
            focusedId: s.focusedId === id ? (order[0] ?? null) : s.focusedId,
            maximizedId: s.maximizedId === id ? null : s.maximizedId,
          }
        }),

      toggleMaximize: (id) =>
        set((s) => {
          const target = id ?? s.focusedId
          return { maximizedId: s.maximizedId ? null : target, focusedId: target }
        }),

      showCountry: (code) => {
        const s = get()
        const existing = Object.values(s.panels).find((p) => p.fn === 'CTRY')
        if (existing) {
          get().setParams(existing.id, { country: code })
          return // keep focus where the user is clicking (e.g. the map)
        }
        const keep = s.focusedId
        get().open('CTRY', null, { newPanel: true, params: { country: code } })
        if (keep) set({ focusedId: keep })
      },

      resetLayout: () => set(defaultWorkspace()),

      addToWatchlist: (symbol, list) =>
        set((s) => {
          const i = list ?? s.activeWatchlist
          const wl = s.watchlists.map((w, j) =>
            j === i && !w.symbols.includes(symbol) ? { ...w, symbols: [...w.symbols, symbol] } : w,
          )
          return { watchlists: wl }
        }),

      removeFromWatchlist: (symbol, list) =>
        set((s) => {
          const i = list ?? s.activeWatchlist
          return { watchlists: s.watchlists.map((w, j) => (j === i ? { ...w, symbols: w.symbols.filter((x) => x !== symbol) } : w)) }
        }),

      moveInWatchlist: (symbol, delta, list) =>
        set((s) => {
          const i = list ?? s.activeWatchlist
          return {
            watchlists: s.watchlists.map((w, j) => {
              if (j !== i) return w
              const a = [...w.symbols]
              const k = a.indexOf(symbol)
              const t = k + delta
              if (k < 0 || t < 0 || t >= a.length) return w
              ;[a[k], a[t]] = [a[t], a[k]]
              return { ...w, symbols: a }
            }),
          }
        }),

      setActiveWatchlist: (i) => set({ activeWatchlist: i }),

      createWatchlist: (name) =>
        set((s) => ({ watchlists: [...s.watchlists, { name, symbols: [] }], activeWatchlist: s.watchlists.length })),
    }),
    {
      name: 'moneybloom.workspace.v1',
      version: 1,
      partialize: (s) => ({
        panels: s.panels, layout: s.layout, focusedId: s.focusedId,
        watchlists: s.watchlists, activeWatchlist: s.activeWatchlist, recentSymbols: s.recentSymbols,
      }),
    },
  ),
)

/** Convenience: the focused panel (or null). */
export const useFocusedPanel = () => useWorkspace((s) => (s.focusedId ? s.panels[s.focusedId] ?? null : null))
