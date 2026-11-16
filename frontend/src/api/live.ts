// Live quotes: one SSE connection for the union of every symbol any mounted
// component wants. Components subscribe per symbol via useLiveQuote(), so a
// tick re-renders only the rows whose symbol changed.
import { useEffect, useSyncExternalStore } from 'react'
import type { Quote } from './types'

type Listener = () => void

export interface LiveQuote extends Quote {
  /** direction of the last tick vs the previous one, for the bloom effect */
  tick?: 'up' | 'down'
  /** monotonic counter so components can restart animations */
  seq: number
}

const quotes = new Map<string, LiveQuote>()
const listeners = new Map<string, Set<Listener>>()
const wanted = new Map<string, number>() // symbol → refcount
let source: EventSource | null = null
let reconnectTimer: number | undefined
let seq = 0
let connState: 'idle' | 'connecting' | 'open' | 'error' = 'idle'
const connListeners = new Set<Listener>()

function notify(sym: string) {
  listeners.get(sym)?.forEach((l) => l())
}

export function ingest(list: Quote[]) {
  for (const q of list) {
    const prev = quotes.get(q.symbol)
    let tick: LiveQuote['tick']
    if (prev && q.price !== prev.price) tick = q.price > prev.price ? 'up' : 'down'
    quotes.set(q.symbol, { ...q, tick, seq: ++seq })
    notify(q.symbol)
  }
}

function setConn(s: typeof connState) {
  connState = s
  connListeners.forEach((l) => l())
}

function reconnect() {
  window.clearTimeout(reconnectTimer)
  // Debounce: many components mount in the same frame.
  reconnectTimer = window.setTimeout(() => {
    source?.close()
    source = null
    const syms = [...wanted.keys()].sort()
    if (syms.length === 0) {
      setConn('idle')
      return
    }
    setConn('connecting')
    const es = new EventSource(`/api/stream?symbols=${encodeURIComponent(syms.join(','))}`)
    es.addEventListener('open', () => setConn('open'))
    es.addEventListener('error', () => setConn('error'))
    es.addEventListener('quotes', (ev) => {
      try {
        ingest(JSON.parse((ev as MessageEvent).data))
      } catch {
        /* ignore malformed frame */
      }
    })
    source = es
  }, 60)
}

function want(sym: string) {
  const n = wanted.get(sym) ?? 0
  wanted.set(sym, n + 1)
  if (n === 0) reconnect()
}

function unwant(sym: string) {
  const n = (wanted.get(sym) ?? 1) - 1
  if (n <= 0) {
    wanted.delete(sym)
    reconnect()
  } else wanted.set(sym, n)
}

/** Subscribe to live updates for a set of symbols (does not re-render). */
export function useLiveSymbols(symbols: string[]) {
  const key = symbols.join(',')
  useEffect(() => {
    const list = key ? key.split(',') : []
    list.forEach(want)
    return () => list.forEach(unwant)
  }, [key])
}

/** Latest live quote for one symbol; re-renders only when that symbol ticks. */
export function useLiveQuote(symbol: string | null | undefined): LiveQuote | undefined {
  return useSyncExternalStore(
    (cb) => {
      if (!symbol) return () => {}
      let set = listeners.get(symbol)
      if (!set) listeners.set(symbol, (set = new Set()))
      set.add(cb)
      return () => set!.delete(cb)
    },
    () => (symbol ? quotes.get(symbol) : undefined),
  )
}

export function useStreamState() {
  return useSyncExternalStore(
    (cb) => {
      connListeners.add(cb)
      return () => connListeners.delete(cb)
    },
    () => connState,
  )
}
