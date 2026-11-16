const KEY = 'moneybloom.theme'

export type Theme = 'dark' | 'light' | 'system'

export function currentTheme(): Theme {
  try {
    const t = localStorage.getItem(KEY)
    if (t === 'dark' || t === 'light') return t
  } catch {
    /* storage unavailable */
  }
  return 'system'
}

export function applyTheme(t: Theme) {
  const root = document.documentElement
  if (t === 'system') root.removeAttribute('data-theme')
  else root.setAttribute('data-theme', t)
  try {
    if (t === 'system') localStorage.removeItem(KEY)
    else localStorage.setItem(KEY, t)
  } catch {
    /* ignore */
  }
}

export function effectiveTheme(): 'dark' | 'light' {
  const t = currentTheme()
  return t === 'light' ? 'light' : 'dark'
}

export function toggleTheme() {
  applyTheme(effectiveTheme() === 'dark' ? 'light' : 'dark')
}
