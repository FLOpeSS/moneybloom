// Country comparison: /compare?c=BR,AR,MX — up to four countries side by side.
// State lives in the URL (shareable, Back/Forward-safe). Each column shows a
// profile summary, the US travel advisory, and every economy/people/security/
// governance indicator the World Bank (or V-Dem/RSF/TI/UNDP via OWID) covers,
// with a small-multiples row of trend charts underneath.
import { Eye, X } from 'lucide-react'
import { Fragment, useMemo, useState } from 'react'
import { useAdvisories, useCountries, useCountryEconomy, useCountryProfile } from '../api/client'
import type { Country, CountryEconomy, CountryProfile, Indicator } from '../api/types'
import { fmtCompact, fmtNum } from '../lib/format'
import { compareHref, linkProps, mapHref, navigate, type Route } from '../shell/router'
import { useIntel } from '../state/intel'

const MAX = 4

const ADVISORY_LABEL: Record<number, string> = {
  1: 'Exercise normal precautions',
  2: 'Exercise increased caution',
  3: 'Reconsider travel',
  4: 'Do not travel',
}

const CATEGORY_LABEL: Record<Indicator['category'], string> = {
  economy: 'Economy',
  people: 'People',
  security: 'Security',
  governance: 'Governance',
}

const REGIME: Record<number, string> = {
  0: 'Closed autocracy',
  1: 'Electoral autocracy',
  2: 'Electoral democracy',
  3: 'Liberal democracy',
}

// Only these indicators have an unambiguous "better" direction worth flagging.
const HIGHER_BETTER = new Set(['gdp_growth', 'life_expectancy', 'internet', 'electricity', 'democracy', 'press_freedom', 'corruption', 'hdi'])
const LOWER_BETTER = new Set(['inflation', 'unemployment', 'homicide'])

const SUGGESTIONS: string[][] = [
  ['BR', 'AR', 'MX'],
  ['US', 'CN'],
  ['DE', 'FR', 'IT', 'ES'],
  ['IN', 'ID', 'VN'],
]

const MULTI: { id: string; title: string }[] = [
  { id: 'gdp_growth', title: 'Growth' },
  { id: 'inflation', title: 'Inflation' },
  { id: 'unemployment', title: 'Unemployment' },
  { id: 'life_expectancy', title: 'Life expectancy' },
  { id: 'democracy', title: 'Democracy' },
]

function fmtValue(v: number | null | undefined, units: string): string {
  if (v == null || !isFinite(v)) return '—'
  if (units === 'regime') return REGIME[Math.round(v)] ?? '—'
  if (units === '0–1') return fmtNum(v, 2)
  if (units === '0–100') return fmtNum(v, 0)
  if (units === 'US$') return `$${fmtCompact(v)}`
  if (units === 'people') return fmtCompact(v)
  if (units === '%' || units === '% of GDP') return `${fmtNum(v, 1)}%`
  if (units === 'years') return `${fmtNum(v, 1)} yrs`
  if (units === 'index') return fmtNum(v, 1)
  if (units === 'per km²') return `${fmtNum(v, 1)}/km²`
  if (units === 'km²') return `${fmtCompact(v)} km²`
  if (units === 'per 100k') return fmtNum(v, 1)
  return fmtCompact(v)
}

function latestOf(economy: CountryEconomy | undefined, id: string): { value: number; date: string } | undefined {
  const ind = economy?.indicators.find((i) => i.id === id)
  if (!ind || !ind.points.length) return undefined
  const p = ind.points[ind.points.length - 1]
  return { value: p.value, date: p.date }
}

function yearOf(date: string | undefined): string {
  return date ? date.slice(0, 4) : ''
}

function bestFor(id: string, values: (number | undefined)[]): { v: number } | null {
  if (!HIGHER_BETTER.has(id) && !LOWER_BETTER.has(id)) return null
  const higher = HIGHER_BETTER.has(id)
  const nums = values.filter((v): v is number => v != null && isFinite(v))
  if (nums.length < 2) return null
  return { v: higher ? Math.max(...nums) : Math.min(...nums) }
}

function resolveCountry(input: string, list: Country[], loose = false): Country | undefined {
  const t = input.trim()
  if (!t) return undefined
  const u = t.toUpperCase()
  const byCode = list.find((c) => c.code === u)
  if (byCode) return byCode
  const byName = list.find((c) => c.name.toLowerCase() === t.toLowerCase())
  if (byName) return byName
  if (loose && t.length >= 3) return list.find((c) => c.name.toLowerCase().includes(t.toLowerCase()))
  return undefined
}

interface Col {
  code: string
  name: string
  meta?: Country
  profile?: CountryProfile
  economy?: CountryEconomy
}

function MultiChart({ title, series }: { title: string; series: { code: string; values: number[] }[] }) {
  const active = series.filter((s) => s.values.length >= 2)
  const W = 340
  const H = 56
  const T = 6
  const B = 8
  const L = 6
  const R = 42
  let lo = Infinity
  let hi = -Infinity
  for (const s of active) for (const v of s.values) if (isFinite(v)) { if (v < lo) lo = v; if (v > hi) hi = v }
  const span = hi - lo || 1
  const iw = W - L - R
  const x = (i: number, n: number) => L + (n <= 1 ? iw / 2 : (i * iw) / (n - 1))
  const y = (v: number) => T + (1 - (v - lo) / span) * (H - T - B)
  return (
    <figure className="cmp-multi">
      <figcaption className="cmp-multi-title">{title}</figcaption>
      <div className="cmp-multi-body">
        {active.length === 0 ? (
          <span className="muted cmp-multi-none">No series</span>
        ) : (
          <svg viewBox={`0 0 ${W} ${H}`} className="cmp-multi-svg" role="img" aria-label={`${title} by country`}>
            {active.map((s, si) => {
              const n = s.values.length
              const color = `var(--cmp-${(si % 4) + 1})`
              const d = s.values.map((v, i) => `${i ? 'L' : 'M'}${x(i, n).toFixed(1)},${y(v).toFixed(1)}`).join('')
              const last = s.values[n - 1]
              const lx = x(n - 1, n)
              const ly = y(last)
              return (
                <g key={s.code}>
                  <path d={d} fill="none" stroke={color} strokeWidth="1.5" vectorEffect="non-scaling-stroke" />
                  <text x={lx + 4} y={ly + 3} className="cmp-multi-label">{s.code}</text>
                </g>
              )
            })}
          </svg>
        )}
      </div>
    </figure>
  )
}

export default function ComparePage({ route }: { route: Extract<Route, { page: 'compare' }> }) {
  const codes = route.countries
  const [addText, setAddText] = useState('')

  const countries = useCountries()
  const advisories = useAdvisories()
  const watch = useIntel((s) => s.watch)
  const toggleWatch = useIntel((s) => s.toggleWatch)

  const s0 = codes[0] ?? null
  const s1 = codes[1] ?? null
  const s2 = codes[2] ?? null
  const s3 = codes[3] ?? null
  const qp0 = useCountryProfile(s0)
  const qp1 = useCountryProfile(s1)
  const qp2 = useCountryProfile(s2)
  const qp3 = useCountryProfile(s3)
  const qe0 = useCountryEconomy(s0)
  const qe1 = useCountryEconomy(s1)
  const qe2 = useCountryEconomy(s2)
  const qe3 = useCountryEconomy(s3)

  const metaByCode = useMemo(() => {
    const m = new Map<string, Country>()
    for (const c of countries.data ?? []) m.set(c.code, c)
    return m
  }, [countries.data])

  const countryList = useMemo(
    () => [...(countries.data ?? [])].sort((a, b) => a.name.localeCompare(b.name)),
    [countries.data],
  )

  const cols: Col[] = []
  for (const r of [
    { code: s0, profile: qp0.data, economy: qe0.data },
    { code: s1, profile: qp1.data, economy: qe1.data },
    { code: s2, profile: qp2.data, economy: qe2.data },
    { code: s3, profile: qp3.data, economy: qe3.data },
  ]) {
    if (!r.code) continue
    cols.push({
      code: r.code,
      meta: metaByCode.get(r.code),
      profile: r.profile,
      economy: r.economy,
      name: r.profile?.name ?? metaByCode.get(r.code)?.name ?? r.code,
    })
  }

  const setCodes = (next: string[]) => navigate(compareHref(next), { replace: true })
  const add = (code: string) => {
    if (codes.includes(code) || codes.length >= MAX) return
    setCodes([...codes, code])
  }
  const remove = (code: string) => setCodes(codes.filter((c) => c !== code))
  const watchAll = () => {
    for (const c of codes) if (!watch.includes(c)) toggleWatch(c)
  }

  // Union of every indicator across the compared countries, in backend order.
  const indicatorMetas: Indicator[] = []
  const seen = new Set<string>()
  for (const c of cols) {
    for (const ind of c.economy?.indicators ?? []) {
      if (!seen.has(ind.id)) {
        seen.add(ind.id)
        indicatorMetas.push(ind)
      }
    }
  }

  return (
    <main className="cmp-page">
      <section className="pf">
        <header className="pf-head">
          <span className="pf-code">CMP</span>
          <span className="pf-title">
            <strong>Compare</strong>
            <span className="pf-fn">Side-by-side country comparison</span>
          </span>
        </header>

        <div className="cmp-toolbar">
          {codes.map((code) => (
            <span key={code} className="cmp-chip">
              <span className="cmp-chip-name">{metaByCode.get(code)?.name ?? code}</span>
              <span className="cmp-chip-code">{code}</span>
              <button
                className="cmp-chip-remove"
                type="button"
                aria-label={`Remove ${metaByCode.get(code)?.name ?? code}`}
                onClick={() => remove(code)}
              >
                <X size={12} />
              </button>
            </span>
          ))}
          <span className="cmp-add-wrap">
            <input
              className="cmp-add"
              list="cmp-countries"
              placeholder={codes.length >= MAX ? 'Max 4 countries' : 'Add country'}
              aria-label="Add a country to compare"
              value={addText}
              disabled={codes.length >= MAX}
              onChange={(e) => {
                const v = e.target.value
                setAddText(v)
                const c = resolveCountry(v, countryList)
                if (c) { add(c.code); setAddText('') }
              }}
              onKeyDown={(e) => {
                if (e.key === 'Enter') {
                  e.preventDefault()
                  const c = resolveCountry(addText, countryList, true)
                  if (c) { add(c.code); setAddText('') }
                }
              }}
            />
            <datalist id="cmp-countries">
              {countryList.map((c) => <option key={c.code} value={c.name}>{c.code}</option>)}
            </datalist>
          </span>
          <button className="cmp-watchall" type="button" onClick={watchAll} disabled={codes.length === 0} title="Watch all compared countries">
            <Eye size={13} /> Watch all
          </button>
        </div>

        {codes.length === 0 ? (
          <div className="cmp-empty">
            <strong>Pick two to four countries to compare</strong>
            <span className="cmp-empty-hint">Add countries above, or try one of these sets.</span>
            <div className="cmp-suggests">
              {SUGGESTIONS.map((set) => (
                <button key={set.join(',')} className="cmp-suggest" type="button" onClick={() => setCodes(set)}>
                  {set.join(', ')}
                </button>
              ))}
            </div>
          </div>
        ) : (
          <div className="cmp-scroll">
            <table className="cmp-table">
              <thead>
                <tr>
                  <th className="cmp-corner" scope="col">Metric</th>
                  {cols.map((c) => (
                    <th key={c.code} scope="col">
                      <a {...linkProps(mapHref(c.code))} className="cmp-head" title={`Open ${c.name} dossier`}>
                        {c.profile?.flagUrl && <img className="cmp-head-flag" src={c.profile.flagUrl} alt="" loading="lazy" />}
                        <span className="cmp-head-name">{c.name}</span>
                        <span className="cmp-head-code">{c.code}</span>
                      </a>
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                <tr className="cmp-sec"><th colSpan={cols.length + 1}>Profile</th></tr>
                <tr>
                  <th className="cmp-label" scope="row">Capital</th>
                  {cols.map((c) => <td key={c.code}>{c.profile?.capital ?? c.meta?.capital ?? '—'}</td>)}
                </tr>
                <tr>
                  <th className="cmp-label" scope="row">Government</th>
                  {cols.map((c) => <td key={c.code}>{c.profile?.government ?? '—'}</td>)}
                </tr>
                <tr>
                  <th className="cmp-label" scope="row">Head of state</th>
                  {cols.map((c) => <td key={c.code}>{c.profile?.headOfState ?? '—'}</td>)}
                </tr>
                <tr>
                  <th className="cmp-label" scope="row">Population</th>
                  {cols.map((c) => (
                    <td key={c.code} className="r num" title={c.profile?.population != null ? fmtNum(c.profile.population, 0) : undefined}>
                      {c.profile?.population != null ? fmtCompact(c.profile.population) : '—'}
                    </td>
                  ))}
                </tr>
                <tr>
                  <th className="cmp-label" scope="row">Area</th>
                  {cols.map((c) => (
                    <td key={c.code} className="r num">
                      {c.profile?.areaKm2 != null ? `${fmtCompact(c.profile.areaKm2)} km²` : '—'}
                    </td>
                  ))}
                </tr>

                <tr className="cmp-sec"><th colSpan={cols.length + 1}>Risk</th></tr>
                <tr>
                  <th className="cmp-label" scope="row">US advisory</th>
                  {cols.map((c) => {
                    const adv = advisories.data?.[c.code]
                    return (
                      <td key={c.code}>
                        {adv ? (
                          <span className={`cmp-adv cmp-adv-${adv.level}`}>
                            <span className="cmp-adv-dot" aria-hidden />
                            Level {adv.level}
                            <span className="muted"> · {ADVISORY_LABEL[adv.level]}</span>
                          </span>
                        ) : (
                          <span className="muted">—</span>
                        )}
                      </td>
                    )
                  })}
                </tr>

                {(['economy', 'people', 'security', 'governance'] as const).map((cat) => {
                  const inds = indicatorMetas.filter((i) => i.category === cat)
                  if (!inds.length) return null
                  return (
                    <Fragment key={cat}>
                      <tr className="cmp-sec"><th colSpan={cols.length + 1}>{CATEGORY_LABEL[cat]}</th></tr>
                      {inds.map((ind) => {
                        const values = cols.map((c) => latestOf(c.economy, ind.id)?.value)
                        const best = bestFor(ind.id, values)
                        return (
                          <tr key={ind.id}>
                            <th className="cmp-label" scope="row">{ind.title}</th>
                            {cols.map((c) => {
                              const lv = latestOf(c.economy, ind.id)
                              const v = lv?.value
                              const isBest = !!best && v != null && isFinite(v) && v === best.v
                              return (
                                <td key={c.code} className={`r${isBest ? ' cmp-best' : ''}`}>
                                  <span className="cmp-val num">{fmtValue(v, ind.units)}</span>
                                  {lv && <span className="cmp-year muted">{yearOf(lv.date)}</span>}
                                  {isBest && <span className="cmp-sronly">best</span>}
                                </td>
                              )
                            })}
                          </tr>
                        )
                      })}
                    </Fragment>
                  )
                })}
              </tbody>
            </table>

            <div className="cmp-multiples">
              {MULTI.map((m) => (
                <MultiChart
                  key={m.id}
                  title={m.title}
                  series={cols.map((c) => ({
                    code: c.code,
                    values: (c.economy?.indicators.find((i) => i.id === m.id)?.points ?? []).map((p) => p.value),
                  }))}
                />
              ))}
            </div>
          </div>
        )}
      </section>
    </main>
  )
}
