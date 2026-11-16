// Number/date formatting. All formatters are memoised Intl instances.

const cache = new Map<string, Intl.NumberFormat>()
function nf(min: number, max: number, extra?: Intl.NumberFormatOptions) {
  const k = `${min}|${max}|${JSON.stringify(extra ?? {})}`
  let f = cache.get(k)
  if (!f) {
    f = new Intl.NumberFormat('en-US', { minimumFractionDigits: min, maximumFractionDigits: max, ...extra })
    cache.set(k, f)
  }
  return f
}

/** Price with precision that adapts to magnitude (0.000123 → 6dp, 12345 → 2dp). */
export function fmtPrice(v: number | null | undefined): string {
  if (v == null || !isFinite(v)) return '—'
  const a = Math.abs(v)
  if (a === 0) return '0.00'
  if (a < 0.01) return nf(4, 6).format(v)
  if (a < 1) return nf(4, 4).format(v)
  return nf(2, 2).format(v)
}

export function fmtNum(v: number | null | undefined, dp = 2): string {
  if (v == null || !isFinite(v)) return '—'
  return nf(dp, dp).format(v)
}

/** Signed change: +1.27 / −0.36 (true minus sign). */
export function fmtChange(v: number | null | undefined, dp = 2): string {
  if (v == null || !isFinite(v)) return '—'
  const s = nf(dp, dp).format(Math.abs(v))
  return v > 0 ? `+${s}` : v < 0 ? `−${s}` : s
}

export function fmtPct(v: number | null | undefined, dp = 2): string {
  if (v == null || !isFinite(v)) return '—'
  return `${fmtChange(v, dp)}%`
}

/** Compact: 1.23K, 4.5M, 2.1B, 3.4T. */
export function fmtCompact(v: number | null | undefined, dp = 2): string {
  if (v == null || !isFinite(v)) return '—'
  const a = Math.abs(v)
  const sign = v < 0 ? '−' : ''
  if (a >= 1e12) return `${sign}${nf(0, dp).format(a / 1e12)}T`
  if (a >= 1e9) return `${sign}${nf(0, dp).format(a / 1e9)}B`
  if (a >= 1e6) return `${sign}${nf(0, dp).format(a / 1e6)}M`
  if (a >= 1e3) return `${sign}${nf(0, dp).format(a / 1e3)}K`
  return `${sign}${nf(0, dp).format(a)}`
}

export type Direction = 'up' | 'down' | 'flat'
export const dir = (v: number | null | undefined): Direction =>
  v == null || v === 0 || !isFinite(v) ? 'flat' : v > 0 ? 'up' : 'down'

const dtf = new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric', year: 'numeric' })
const tf = new Intl.DateTimeFormat('en-US', { hour: '2-digit', minute: '2-digit', hour12: false })

export function fmtDate(iso: string | number | Date | null | undefined): string {
  if (iso == null) return '—'
  // A bare "YYYY-MM-DD" is a calendar date, not an instant: parse it as local
  // midnight so it never shows the day before west of UTC.
  if (typeof iso === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(iso)) {
    const [y, m, day] = iso.split('-').map(Number)
    return dtf.format(new Date(y, m - 1, day))
  }
  const d = iso instanceof Date ? iso : new Date(iso)
  return isNaN(d.getTime()) ? '—' : dtf.format(d)
}

/** "14:32" if today, "Nov 13" this year, else "Nov 13, 2025". */
export function fmtWhen(iso: string | null | undefined): string {
  if (!iso) return '—'
  const d = new Date(iso)
  if (isNaN(d.getTime())) return '—'
  const now = new Date()
  if (d.toDateString() === now.toDateString()) return tf.format(d)
  if (d.getFullYear() === now.getFullYear()) return d.toLocaleDateString('en-US', { month: 'short', day: 'numeric' })
  return dtf.format(d)
}

/** "3m", "2h", "4d" ago. */
export function fmtAgo(iso: string | null | undefined): string {
  if (!iso) return ''
  const s = (Date.now() - new Date(iso).getTime()) / 1000
  if (!isFinite(s)) return ''
  if (s < 60) return 'now'
  if (s < 3600) return `${Math.floor(s / 60)}m`
  if (s < 86400) return `${Math.floor(s / 3600)}h`
  return `${Math.floor(s / 86400)}d`
}
