import { Maximize2, Minimize2, X } from 'lucide-react'
import { Component, Fragment, Suspense, useCallback, useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { Panel, PanelGroup, PanelResizeHandle } from 'react-resizable-panels'
import { FN_BY_CODE, type PanelProps } from '../panels/registry'
import { Loading } from '../components/States'
import { LINK_GROUPS, useWorkspace, type FnCode, type LinkGroup, type OpenOpts } from '../state/workspace'

function useNarrow(query = '(max-width: 760px)') {
  const [narrow, setNarrow] = useState(() => window.matchMedia(query).matches)
  useEffect(() => {
    const mq = window.matchMedia(query)
    const on = () => setNarrow(mq.matches)
    mq.addEventListener('change', on)
    return () => mq.removeEventListener('change', on)
  }, [query])
  return narrow
}

export function Workspace() {
  const layout = useWorkspace((s) => s.layout)
  const maximizedId = useWorkspace((s) => s.maximizedId)
  const narrow = useNarrow()

  if (maximizedId) {
    return (
      <main className="workspace">
        <PanelFrame id={maximizedId} index={layout.flat().indexOf(maximizedId)} />
      </main>
    )
  }
  if (!layout.length) {
    return (
      <main className="workspace workspace-empty">
        <div className="state">
          <strong>No panels open</strong>
          <span className="state-hint">Type a ticker or a function like <code>GP</code> or <code>N</code> in the command line.</span>
        </div>
      </main>
    )
  }
  if (narrow) {
    // Phones: panels stack in one scrolling column, in layout order.
    return (
      <main className="workspace workspace-stack">
        {layout.flat().map((id, i) => (
          <div className="stack-item" key={id}>
            <PanelFrame id={id} index={i} />
          </div>
        ))}
      </main>
    )
  }
  let idx = 0
  return (
    <main className="workspace">
      <PanelGroup direction="horizontal" key={layout.map((c) => c.length).join('-')}>
        {layout.map((col, ci) => (
          <Fragment key={col.join('|')}>
            {ci > 0 && <PanelResizeHandle className="rh rh-v" />}
            <Panel minSize={14} defaultSize={ci === 1 && layout.length === 3 ? 40 : 100 / layout.length}>
              <PanelGroup direction="vertical">
                {col.map((id, ri) => {
                  const i = idx++
                  return (
                    <Fragment key={id}>
                      {ri > 0 && <PanelResizeHandle className="rh rh-h" />}
                      <Panel minSize={12}>
                        <PanelFrame id={id} index={i} />
                      </Panel>
                    </Fragment>
                  )
                })}
              </PanelGroup>
            </Panel>
          </Fragment>
        ))}
      </PanelGroup>
    </main>
  )
}

function useWidth(ref: React.RefObject<HTMLElement | null>) {
  const [w, setW] = useState(600)
  useLayoutEffect(() => {
    if (!ref.current) return
    const ro = new ResizeObserver(([e]) => setW(Math.round(e.contentRect.width)))
    ro.observe(ref.current)
    return () => ro.disconnect()
  }, [ref])
  return w
}

const GROUP_LABEL: Record<LinkGroup, string> = { amber: 'Saffron', cyan: 'Cyan', violet: 'Violet', rose: 'Rose' }

function PanelFrame({ id, index }: { id: string; index: number }) {
  const panel = useWorkspace((s) => s.panels[id])
  const focused = useWorkspace((s) => s.focusedId === id)
  const maximized = useWorkspace((s) => s.maximizedId === id)
  const st = useWorkspace.getState
  const bodyRef = useRef<HTMLDivElement>(null)
  const width = useWidth(bodyRef)

  const setSymbol = useCallback((sym: string) => st().setSymbol(id, sym), [id, st])
  const setParams = useCallback((p: Record<string, unknown>) => st().setParams(id, p), [id, st])
  const open = useCallback(
    (fn: FnCode, symbol: string | null, opts?: OpenOpts) => {
      st().focus(id)
      st().open(fn, symbol, opts)
    },
    [id, st],
  )

  useEffect(() => {
    if (focused && document.activeElement === document.body) bodyRef.current?.focus({ preventScroll: true })
  }, [focused])

  if (!panel) return null
  const def = FN_BY_CODE[panel.fn] ?? FN_BY_CODE.HELP
  const Comp = def.component
  const props: PanelProps = { panel, focused, width, setSymbol, setParams, open }

  const cycleGroup = () => {
    const order: (LinkGroup | null)[] = [...LINK_GROUPS, null]
    const next = order[(order.indexOf(panel.group) + 1) % order.length]
    st().setGroup(id, next)
  }

  return (
    <section
      className={`pf${focused ? ' focused' : ''}`}
      data-panel-id={id}
      aria-label={`${def.title}${panel.symbol && def.needsSymbol ? ` — ${panel.symbol}` : ''}`}
      onMouseDownCapture={() => !focused && st().focus(id)}
      onFocusCapture={() => !focused && st().focus(id)}
    >
      <header className="pf-head">
        <button
          className={`pf-link ${panel.group ? `link-${panel.group}` : 'link-none'}`}
          onClick={cycleGroup}
          title={panel.group ? `Linked: ${GROUP_LABEL[panel.group]} — click to change` : 'Not linked — click to link'}
          aria-label={panel.group ? `Link group ${GROUP_LABEL[panel.group]}. Change link group` : 'Not linked. Set link group'}
        />
        <span className="pf-code">{def.code}</span>
        <span className="pf-title">
          {def.needsSymbol && panel.symbol ? <strong>{panel.symbol}</strong> : null}
          {panel.fn === 'CTRY' && typeof panel.params.country === 'string' ? <strong>{panel.params.country}</strong> : null}
          <span className="pf-fn">{def.title}</span>
        </span>
        <span className="pf-index" aria-hidden title={`Alt+${index + 1}`}>{index + 1}</span>
        <button className="icon-btn" onClick={() => st().toggleMaximize(id)} aria-label={maximized ? 'Restore panel' : 'Maximise panel'} title={maximized ? 'Restore (Ctrl ⏎)' : 'Maximise (Ctrl ⏎)'}>
          {maximized ? <Minimize2 size={13} /> : <Maximize2 size={13} />}
        </button>
        <button className="icon-btn" onClick={() => st().close(id)} aria-label="Close panel" title="Close (Ctrl W)">
          <X size={14} />
        </button>
      </header>
      <div className="panel-body" ref={bodyRef} tabIndex={-1}>
        <PanelBoundary key={`${panel.fn}:${panel.symbol}`}>
          <Suspense fallback={<Loading />}>
            <Comp {...props} />
          </Suspense>
        </PanelBoundary>
      </div>
    </section>
  )
}

/** A crashing panel must never take down the terminal. */
class PanelBoundary extends Component<{ children: ReactNode }, { err: Error | null }> {
  state = { err: null as Error | null }
  static getDerivedStateFromError(err: Error) {
    return { err }
  }
  render() {
    if (this.state.err) {
      return (
        <div className="state" role="alert">
          <strong>This panel hit an error</strong>
          <span className="state-hint">{this.state.err.message}</span>
          <button className="btn" onClick={() => this.setState({ err: null })}>Reload panel</button>
        </div>
      )
    }
    return this.props.children
  }
}
