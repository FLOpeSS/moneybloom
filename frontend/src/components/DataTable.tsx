import { useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'

export interface Column<T> {
  key: string
  header: string
  /** cell renderer */
  cell: (row: T) => ReactNode
  /** value used for sorting; omit to make the column unsortable */
  sort?: (row: T) => number | string | null | undefined
  align?: 'left' | 'right'
  width?: number | string
  /** hide below this panel width (px) — keeps narrow panels readable */
  minPanelWidth?: number
  title?: string
}

interface Props<T> {
  rows: T[]
  columns: Column<T>[]
  rowKey: (row: T) => string
  /** Enter / double-click / click on a row */
  onActivate?: (row: T) => void
  /** optional extra key handling for the focused row (e.g. Delete) */
  onRowKey?: (row: T, e: KeyboardEvent) => void
  initialSort?: { key: string; desc?: boolean }
  /** label for screen readers */
  label: string
  /** current panel width, for responsive column hiding */
  width?: number
  selectedKey?: string | null
  dense?: boolean
}

/**
 * Sortable, keyboard-navigable table. ↑/↓ moves the cursor, Enter activates,
 * Home/End jump. Click a header to sort; click again to flip.
 */
export function DataTable<T>({
  rows, columns, rowKey, onActivate, onRowKey, initialSort, label, width, selectedKey, dense,
}: Props<T>) {
  const [sort, setSort] = useState<{ key: string; desc: boolean } | null>(
    initialSort ? { key: initialSort.key, desc: initialSort.desc ?? false } : null,
  )
  const [cursor, setCursor] = useState(0)
  const bodyRef = useRef<HTMLTableSectionElement>(null)

  const visible = columns.filter((c) => !c.minPanelWidth || !width || width >= c.minPanelWidth)

  const sorted = useMemo(() => {
    if (!sort) return rows
    const col = columns.find((c) => c.key === sort.key)
    if (!col?.sort) return rows
    const get = col.sort
    return [...rows].sort((a, b) => {
      const va = get(a)
      const vb = get(b)
      if (va == null && vb == null) return 0
      if (va == null) return 1
      if (vb == null) return -1
      const r = typeof va === 'number' && typeof vb === 'number' ? va - vb : String(va).localeCompare(String(vb))
      return sort.desc ? -r : r
    })
  }, [rows, columns, sort])

  const clamp = (i: number) => Math.max(0, Math.min(sorted.length - 1, i))

  function focusRow(i: number) {
    const idx = clamp(i)
    setCursor(idx)
    const tr = bodyRef.current?.children[idx] as HTMLElement | undefined
    tr?.focus({ preventScroll: false })
  }

  function onKey(e: KeyboardEvent<HTMLTableSectionElement>) {
    const row = sorted[cursor]
    switch (e.key) {
      case 'ArrowDown': e.preventDefault(); focusRow(cursor + 1); break
      case 'ArrowUp': e.preventDefault(); focusRow(cursor - 1); break
      case 'Home': e.preventDefault(); focusRow(0); break
      case 'End': e.preventDefault(); focusRow(sorted.length - 1); break
      case 'PageDown': e.preventDefault(); focusRow(cursor + 10); break
      case 'PageUp': e.preventDefault(); focusRow(cursor - 10); break
      case 'Enter': if (row && onActivate) { e.preventDefault(); onActivate(row) } break
      default: if (row && onRowKey) onRowKey(row, e)
    }
  }

  return (
    <table className={`dt${dense ? ' dt-dense' : ''}`} aria-label={label}>
      <thead>
        <tr>
          {visible.map((c) => {
            const active = sort?.key === c.key
            return (
              <th
                key={c.key}
                style={{ width: c.width, textAlign: c.align ?? 'left' }}
                aria-sort={active ? (sort!.desc ? 'descending' : 'ascending') : undefined}
                title={c.title}
              >
                {c.sort ? (
                  <button
                    className={`dt-sort${active ? ' active' : ''}`}
                    onClick={() => setSort(active ? { key: c.key, desc: !sort!.desc } : { key: c.key, desc: c.align === 'right' })}
                  >
                    {c.header}
                    <span className="dt-arrow" aria-hidden>{active ? (sort!.desc ? '▾' : '▴') : ''}</span>
                  </button>
                ) : (
                  c.header
                )}
              </th>
            )
          })}
        </tr>
      </thead>
      <tbody ref={bodyRef} onKeyDown={onKey}>
        {sorted.map((r, i) => {
          const k = rowKey(r)
          return (
            <tr
              key={k}
              tabIndex={i === cursor ? 0 : -1}
              aria-selected={selectedKey === k || undefined}
              className={selectedKey === k ? 'selected' : undefined}
              onFocus={() => setCursor(i)}
              onClick={() => { setCursor(i); onActivate?.(r) }}
            >
              {visible.map((c) => (
                <td key={c.key} style={{ textAlign: c.align ?? 'left' }}>{c.cell(r)}</td>
              ))}
            </tr>
          )
        })}
      </tbody>
    </table>
  )
}
