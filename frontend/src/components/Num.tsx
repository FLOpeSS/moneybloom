import { useEffect, useRef } from 'react'
import { useLiveQuote } from '../api/live'
import { dir, fmtChange, fmtPct, fmtPrice } from '../lib/format'

/** Coloured signed change, e.g. +1.27 or −0.36%. */
export function Change({ value, pct, dp = 2 }: { value: number | null | undefined; pct?: boolean; dp?: number }) {
  return <span className={`num ${dir(value)}`}>{pct ? fmtPct(value, dp) : fmtChange(value, dp)}</span>
}

/**
 * The signature "bloom": when the price ticks, the cell washes with the tick
 * colour and fades. Restarts on every tick via the quote's seq counter.
 */
export function useBloom<T extends HTMLElement>(seq: number | undefined, tick: 'up' | 'down' | undefined) {
  const ref = useRef<T>(null)
  useEffect(() => {
    const el = ref.current
    if (!el || !tick || seq === undefined) return
    el.classList.remove('bloom-up', 'bloom-down')
    void el.offsetWidth // restart animation
    el.classList.add(tick === 'up' ? 'bloom-up' : 'bloom-down')
  }, [seq, tick])
  return ref
}

/** Live price for a symbol with bloom, falling back to a static value. */
export function LivePrice({ symbol, fallback }: { symbol: string; fallback?: number }) {
  const q = useLiveQuote(symbol)
  const ref = useBloom<HTMLSpanElement>(q?.seq, q?.tick)
  return (
    <span ref={ref} className="num bloom">
      {fmtPrice(q?.price ?? fallback)}
    </span>
  )
}
