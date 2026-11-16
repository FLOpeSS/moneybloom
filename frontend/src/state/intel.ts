// OSINT analyst state: watched countries, alert inbox and per-country notes.
// Persisted in this browser only (localStorage).
import { create } from 'zustand'
import { persist } from 'zustand/middleware'
import type { CountryStatus } from '../api/types'

export interface IntelAlert {
  id: string
  code: string // ISO2
  title: string // e.g. "Travel advisory raised to level 4"
  detail?: string
  at: string // ISO time detected
  read: boolean
}

interface IntelState {
  watch: string[] // ISO2 codes, in the order added
  /** last status seen per watched country — used to detect changes */
  lastStatus: Record<string, CountryStatus>
  alerts: IntelAlert[] // newest first, capped
  notes: Record<string, string> // ISO2 → markdown text

  toggleWatch: (code: string) => void
  isWatched: (code: string) => boolean
  setLastStatus: (s: CountryStatus) => void
  pushAlerts: (a: IntelAlert[]) => void
  markAllRead: () => void
  clearAlerts: () => void
  setNote: (code: string, text: string) => void
}

export const useIntel = create<IntelState>()(
  persist(
    (set, get) => ({
      watch: [],
      lastStatus: {},
      alerts: [],
      notes: {},
      toggleWatch: (code) =>
        set((s) => ({ watch: s.watch.includes(code) ? s.watch.filter((c) => c !== code) : [...s.watch, code] })),
      isWatched: (code) => get().watch.includes(code),
      setLastStatus: (st) => set((s) => ({ lastStatus: { ...s.lastStatus, [st.code]: st } })),
      pushAlerts: (a) => set((s) => ({ alerts: [...a, ...s.alerts].slice(0, 200) })),
      markAllRead: () => set((s) => ({ alerts: s.alerts.map((x) => ({ ...x, read: true })) })),
      clearAlerts: () => set({ alerts: [] }),
      setNote: (code, text) => set((s) => ({ notes: { ...s.notes, [code]: text } })),
    }),
    { name: 'moneybloom.intel.v1', version: 1 },
  ),
)
