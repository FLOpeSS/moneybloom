import { useMemo, useRef, useState, type KeyboardEvent } from 'react'
import { useNews } from '../api/client'
import type { NewsItem } from '../api/types'
import { Toolbar } from '../components/Controls'
import { Empty, QueryView } from '../components/States'
import { fmtWhen } from '../lib/format'
import type { PanelProps } from './registry'

function dayLabel(iso: string): string {
  const d = new Date(iso)
  if (isNaN(d.getTime())) return 'Earlier'
  const now = new Date()
  const startOf = (x: Date) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime()
  const diff = Math.round((startOf(now) - startOf(d)) / 86400000)
  if (diff <= 0) return 'Today'
  if (diff === 1) return 'Yesterday'
  return d.toLocaleDateString('en-US', { month: 'short', day: 'numeric' })
}

export default function NewsPanel({ panel, setSymbol }: PanelProps) {
  const symbol = panel.symbol
  const query = useNews(symbol)
  const [filter, setFilter] = useState('')
  const listRef = useRef<HTMLDivElement>(null)

  const filtered = useMemo(() => {
    const items = query.data ?? []
    const q = filter.trim().toLowerCase()
    if (!q) return items
    return items.filter((i) => i.title.toLowerCase().includes(q))
  }, [query.data, filter])

  const groups = useMemo(() => {
    const out: { label: string; items: NewsItem[] }[] = []
    for (const it of filtered) {
      const label = dayLabel(it.published)
      const last = out[out.length - 1]
      if (last && last.label === label) last.items.push(it)
      else out.push({ label, items: [it] })
    }
    return out
  }, [filtered])

  function move(e: KeyboardEvent<HTMLElement>, dir: 1 | -1) {
    const rows = Array.from(listRef.current?.querySelectorAll<HTMLElement>('[data-news]') ?? [])
    const i = rows.indexOf(e.currentTarget)
    const next = rows[i + dir]
    if (next) {
      e.preventDefault()
      next.focus()
    }
  }

  return (
    <div className="panel-col">
      <Toolbar>
        <input
          className="news-filter"
          type="search"
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
          placeholder="Filter headlines"
          aria-label="Filter headlines"
        />
        <span className="toolbar-spacer" />
        <span className="muted">{filtered.length} items</span>
      </Toolbar>
      <div className="news-sub">{symbol ? `News for ${symbol}` : 'Market news'}</div>
      <div className="panel-scroll" ref={listRef}>
        <QueryView
          query={query}
          isEmpty={(d) => !d.length}
          empty={<Empty title="No news" hint={symbol ? `No recent headlines for ${symbol}` : 'No market headlines right now'} />}
        >
          {() =>
            groups.length === 0 ? (
              <Empty title="No headlines match" hint="Try a different filter" />
            ) : (
              groups.map((g) => (
                <section key={g.label}>
                  <div className="news-day">{g.label}</div>
                  {g.items.map((it) => (
                    <article
                      key={it.id}
                      className="news-row"
                      tabIndex={0}
                      data-news
                      onKeyDown={(e) => {
                        if (e.key === 'ArrowDown') move(e, 1)
                        else if (e.key === 'ArrowUp') move(e, -1)
                        else if (e.key === 'Enter') {
                          e.preventDefault()
                          window.open(it.url, '_blank', 'noopener,noreferrer')
                        }
                      }}
                    >
                      <span className="news-time">{fmtWhen(it.published)}</span>
                      <div className="news-main">
                        <a className="news-title" href={it.url} target="_blank" rel="noreferrer" onClick={(e) => e.stopPropagation()}>
                          {it.title}
                        </a>
                        <div className="news-meta">
                          <span>{it.publisher}</span>
                          {it.symbols?.map((s) => (
                            <button key={s} className="news-chip" onClick={() => setSymbol(s)} title={`Load ${s}`}>
                              {s}
                            </button>
                          ))}
                        </div>
                      </div>
                    </article>
                  ))}
                </section>
              ))
            )
          }
        </QueryView>
      </div>
    </div>
  )
}
