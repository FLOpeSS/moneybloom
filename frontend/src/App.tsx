import { useEffect } from 'react'
import { StatusBar } from './shell/StatusBar'
import { TopBar } from './shell/TopBar'
import { Workspace } from './shell/Workspace'
import { LINK_GROUPS, useWorkspace, type LinkGroup } from './state/workspace'

/** Workspace-level shortcuts (the command line owns Ctrl K and /). */
function useShortcuts() {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const s = useWorkspace.getState()
      const tgt = e.target as HTMLElement
      const typing = tgt.tagName === 'INPUT' || tgt.tagName === 'TEXTAREA' || tgt.isContentEditable
      const mod = e.ctrlKey || e.metaKey

      if (mod && e.key === 'Enter') {
        e.preventDefault()
        s.toggleMaximize()
      } else if (mod && e.key.toLowerCase() === 'w' && !typing) {
        if (s.focusedId) {
          e.preventDefault()
          s.close(s.focusedId)
        }
      } else if (mod && e.shiftKey && e.key.toLowerCase() === 'l') {
        e.preventDefault()
        const p = s.focusedId ? s.panels[s.focusedId] : null
        if (p) {
          const order: (LinkGroup | null)[] = [...LINK_GROUPS, null]
          s.setGroup(p.id, order[(order.indexOf(p.group) + 1) % order.length])
        }
      } else if (e.altKey && /^[1-9]$/.test(e.key)) {
        const id = s.layout.flat()[Number(e.key) - 1]
        if (id) {
          e.preventDefault()
          s.focus(id)
          ;(document.querySelector(`[data-panel-id="${id}"] .panel-body`) as HTMLElement | null)?.focus()
        }
      } else if (e.key === 'Tab' && !typing && !mod && !e.altKey) {
        // Tab moves between panels unless focus is inside a table (rows use arrows).
        e.preventDefault()
        s.cycleFocus(e.shiftKey ? -1 : 1)
        const id = useWorkspace.getState().focusedId
        ;(document.querySelector(`[data-panel-id="${id}"] .panel-body`) as HTMLElement | null)?.focus()
      } else if (e.key === 'Escape' && s.maximizedId && !typing) {
        s.toggleMaximize()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])
}

export default function App() {
  useShortcuts()
  return (
    <div className="app">
      <TopBar />
      <Workspace />
      <StatusBar />
    </div>
  )
}
