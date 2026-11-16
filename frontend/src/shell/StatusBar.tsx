import { useHealth } from '../api/client'
import { useStreamState } from '../api/live'

const STREAM_LABEL = { idle: 'Live: idle', connecting: 'Live: connecting', open: 'Live', error: 'Live: reconnecting' }

export function StatusBar() {
  const health = useHealth()
  const stream = useStreamState()
  const providers = health.data?.providers ?? []
  return (
    <footer className="statusbar">
      <span className={`sb-item sb-stream sb-${stream}`} title="Live quote stream">
        <span className="sb-dot" aria-hidden />
        {STREAM_LABEL[stream]}
      </span>
      <span className="sb-sep" aria-hidden />
      <span className="sb-providers" aria-label="Data sources">
        {health.isError && <span className="sb-item down">Backend unreachable</span>}
        {providers.map((p) => {
          const state = p.coolingOff ? 'cool' : p.calls === 0 ? 'idle' : p.ok ? 'ok' : 'err'
          const title = [
            p.name,
            p.calls ? `${p.calls} calls, ${p.errors} errors` : 'not used yet',
            p.latencyMs ? `~${p.latencyMs} ms` : '',
            p.coolingOff ? 'backing off after rate limit' : '',
            p.lastError && !p.ok ? `last error: ${p.lastError}` : '',
          ].filter(Boolean).join(' · ')
          return (
            <span key={p.name} className={`sb-item sb-prov sb-${state}`} title={title}>
              <span className="sb-dot" aria-hidden />
              {p.name}
              {p.latencyMs > 0 && state === 'ok' && <span className="muted num"> {p.latencyMs}ms</span>}
            </span>
          )
        })}
      </span>
      <span className="sb-spacer" />
      <span className="sb-item muted sb-hints">
        <kbd>Ctrl K</kbd> command <kbd>Tab</kbd> panels <kbd>Ctrl ⏎</kbd> maximise <kbd>HELP</kbd>
      </span>
    </footer>
  )
}
