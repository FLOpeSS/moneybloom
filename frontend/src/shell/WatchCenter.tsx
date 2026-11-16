// Watch centre: the bell in the top bar. Watched countries get live status
// (advisory level, hazards, conflict signals, outages, outbreaks) polled every
// five minutes; changes raise alerts into a persistent inbox and, when the
// user has granted it, a desktop notification.
import { Bell, Star, X } from 'lucide-react'
import { useEffect, useMemo, useRef, useState } from 'react'
import { useAdvisories, useCountries, useCountryStatuses } from '../api/client'
import type { CountryStatus } from '../api/types'
import { fmtWhen } from '../lib/format'
import { linkProps, mapHref } from '../shell/router'
import { useIntel, type IntelAlert } from '../state/intel'

const ADVISORY_LABEL: Record<number, string> = {
  1: 'Exercise normal precautions',
  2: 'Exercise increased caution',
  3: 'Reconsider travel',
  4: 'Do not travel',
}

function changes(prev: CountryStatus, st: CountryStatus, name: string): IntelAlert[] {
  const out: IntelAlert[] = []
  const mk = (title: string): IntelAlert => ({
    id: `${st.code}-${Date.now()}-${out.length}`,
    code: st.code,
    title,
    detail: name,
    at: new Date().toISOString(),
    read: false,
  })

  const pl = prev.advisoryLevel
  const nl = st.advisoryLevel
  if (nl != null && nl !== pl) {
    out.push(mk(pl == null || nl > pl ? `Travel advisory raised to level ${nl}` : `Travel advisory lowered to level ${nl}`))
  }
  if (st.severeHazards > prev.severeHazards) out.push(mk('New severe natural hazard'))
  if (st.outageActive && !prev.outageActive) out.push(mk('Internet outage signal'))
  const delta = st.conflict24h - prev.conflict24h
  if (delta >= 10 && st.conflict24h >= prev.conflict24h * 1.5) out.push(mk(`Spike in conflict/protest signals: ${st.conflict24h} in 24 h`))
  if (st.outbreaks30d > prev.outbreaks30d) out.push(mk('New WHO outbreak notice'))
  return out
}

export function WatchCenter() {
  const [open, setOpen] = useState(false)
  const rootRef = useRef<HTMLDivElement>(null)

  const watch = useIntel((s) => s.watch)
  const alerts = useIntel((s) => s.alerts)
  const lastStatus = useIntel((s) => s.lastStatus)
  const toggleWatch = useIntel((s) => s.toggleWatch)
  const markAllRead = useIntel((s) => s.markAllRead)
  const clearAlerts = useIntel((s) => s.clearAlerts)

  const countries = useCountries()
  const advisories = useAdvisories()
  const statuses = useCountryStatuses(watch)

  const nameByCode = useMemo(() => {
    const m = new Map<string, string>()
    for (const c of countries.data ?? []) m.set(c.code, c.name)
    return m
  }, [countries.data])

  const [notif, setNotif] = useState<string>(
    () => (typeof Notification !== 'undefined' ? Notification.permission : 'unsupported'),
  )

  // Detect changes vs the last stored status; skip the first sighting. Runs on
  // every status poll (the hook refetches every 5 min).
  useEffect(() => {
    const list = statuses.data
    if (!list?.length) return
    const intel = useIntel.getState()
    const found: IntelAlert[] = []
    for (const st of list) {
      const prev = intel.lastStatus[st.code]
      if (!prev) {
        intel.setLastStatus(st)
        continue
      }
      found.push(...changes(prev, st, nameByCode.get(st.code) ?? st.code))
      intel.setLastStatus(st)
    }
    if (found.length) {
      intel.pushAlerts(found)
      if ('Notification' in window && Notification.permission === 'granted') {
        for (const a of found.slice(0, 3)) {
          try { new Notification('MoneyBloom', { body: `${nameByCode.get(a.code) ?? a.code} — ${a.title}` }) } catch { /* blocked */ }
        }
      }
    }
  }, [statuses.data, nameByCode])

  // Close on Escape / outside click.
  useEffect(() => {
    if (!open) return
    const onDown = (e: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) setOpen(false)
    }
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setOpen(false)
    }
    document.addEventListener('mousedown', onDown)
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('mousedown', onDown)
      document.removeEventListener('keydown', onKey)
    }
  }, [open])

  const unread = alerts.filter((a) => !a.read).length

  const requestNotif = async () => {
    if (!('Notification' in window)) return
    const p = await Notification.requestPermission()
    setNotif(p)
  }

  return (
    <div className="watch" ref={rootRef}>
      <button
        type="button"
        className="icon-btn watch-bell"
        aria-label={unread ? `Watch centre, ${unread} unread alerts` : 'Watch centre'}
        aria-haspopup="dialog"
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
      >
        <Bell size={16} />
        {unread > 0 && <span className="watch-count num" aria-hidden>{unread > 99 ? '99+' : unread}</span>}
      </button>

      {open && (
        <div className="watch-pop" role="dialog" aria-label="Watch centre">
          <div className="watch-head">
            <span className="watch-head-title">Watch centre</span>
            {notif === 'default' && (
              <button type="button" className="watch-action" onClick={requestNotif}>Enable desktop alerts</button>
            )}
            {notif === 'granted' && <span className="muted watch-notif">Desktop alerts on</span>}
            {notif === 'denied' && <span className="muted watch-notif">Desktop alerts blocked</span>}
          </div>

          <div className="watch-sec">
            <div className="watch-sec-label">Watched countries</div>
            {watch.length === 0 ? (
              <div className="watch-empty">
                <Star size={14} className="muted" aria-hidden />
                <span>Watch a country from its dossier on the world map to get alerts here.</span>
              </div>
            ) : (
              <ul className="watch-list">
                {watch.map((code) => {
                  const name = nameByCode.get(code) ?? code
                  const adv = advisories.data?.[code]
                  const st = lastStatus[code]
                  return (
                    <li key={code} className="watch-item">
                      <a {...linkProps(mapHref(code))} className="watch-main" title={`Open ${name} dossier`}>
                        <span className="watch-name">{name}</span>
                        {adv && (
                          <span className={`watch-adv watch-adv-${adv.level}`}>
                            <span className="watch-adv-dot" aria-hidden />
                            Level {adv.level}
                            <span className="muted"> · {ADVISORY_LABEL[adv.level]}</span>
                          </span>
                        )}
                        {st && (
                          <span className="watch-badges">
                            {st.conflict24h > 0 && <span className="watch-badge">{st.conflict24h} conflict 24 h</span>}
                            {st.severeHazards > 0 && <span className="watch-badge watch-badge-warn">{st.severeHazards} severe hazards</span>}
                            {st.outageActive && <span className="watch-badge watch-badge-crit">Internet outage</span>}
                            {st.outbreaks30d > 0 && <span className="watch-badge">{st.outbreaks30d} outbreaks 30 d</span>}
                          </span>
                        )}
                      </a>
                      <button type="button" className="watch-unwatch" aria-label={`Unwatch ${name}`} onClick={() => toggleWatch(code)}>
                        <X size={13} />
                      </button>
                    </li>
                  )
                })}
              </ul>
            )}
          </div>

          <div className="watch-sec">
            <div className="watch-sec-label">
              <span>Alerts</span>
              <span className="toolbar-spacer" />
              {alerts.length > 0 && (
                <>
                  <button type="button" className="watch-action" onClick={markAllRead}>Mark all read</button>
                  <button type="button" className="watch-action" onClick={clearAlerts}>Clear</button>
                </>
              )}
            </div>
            {alerts.length === 0 ? (
              <div className="watch-empty muted">No alerts yet. Changes to your watched countries will appear here.</div>
            ) : (
              <ul className="watch-alerts">
                {alerts.map((a) => (
                  <li key={a.id} className={`watch-alert${a.read ? '' : ' unread'}`}>
                    <div className="watch-alert-title">{a.title}</div>
                    <div className="watch-alert-meta muted">
                      <span className="watch-alert-code">{nameByCode.get(a.code) ?? a.code}</span>
                      <span className="watch-alert-time num">{fmtWhen(a.at)}</span>
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </div>
      )}
    </div>
  )
}
