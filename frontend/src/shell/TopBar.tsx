import { Moon, Sun } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useMarketStatus } from '../api/client'
import { CommandLine } from './CommandLine'
import { effectiveTheme, toggleTheme } from './theme'

const etFmt = new Intl.DateTimeFormat('en-US', { timeZone: 'America/New_York', hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false })

function Clock() {
  const [now, setNow] = useState(() => new Date())
  useEffect(() => {
    const id = window.setInterval(() => setNow(new Date()), 1000)
    return () => window.clearInterval(id)
  }, [])
  return <span className="clock num" title="New York time">{etFmt.format(now)} <span className="muted">ET</span></span>
}

export function TopBar() {
  const status = useMarketStatus()
  const [theme, setTheme] = useState(effectiveTheme)
  const s = status.data
  return (
    <header className="topbar">
      <div className="brand" aria-label="MoneyBloom">
        <svg width="22" height="22" viewBox="0 0 32 32" aria-hidden>
          <rect width="32" height="32" rx="7" fill="var(--cmd)" />
          <path d="M7 22 L13 14 L18 18 L25 9" stroke="var(--cmd-ink)" strokeWidth="3" fill="none" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
        <span className="brand-name">MoneyBloom</span>
      </div>
      <CommandLine />
      <div className="topbar-right">
        {s && (
          <span className={`mkt mkt-${s.state}`} title={s.countdown || s.label}>
            <span className="mkt-dot" aria-hidden />
            {s.label}
            {s.countdown && <span className="muted mkt-count"> · {s.countdown.replace(/^Market /, '')}</span>}
          </span>
        )}
        <Clock />
        <button
          className="icon-btn"
          onClick={() => { toggleTheme(); setTheme(effectiveTheme()) }}
          aria-label={theme === 'dark' ? 'Switch to light theme' : 'Switch to dark theme'}
          title="Toggle theme"
        >
          {theme === 'dark' ? <Sun size={15} /> : <Moon size={15} />}
        </button>
      </div>
    </header>
  )
}
