import { createContext, useContext, useEffect, useState, type ReactNode } from 'react'

type Theme = 'light' | 'dark'

const STORAGE_KEY = 'software-factory-theme'
const DARK_CLASS = 'pf-v6-theme-dark'

function systemPrefersDark(): boolean {
  return window.matchMedia?.('(prefers-color-scheme: dark)').matches ?? false
}

function storedTheme(): Theme | null {
  const v = localStorage.getItem(STORAGE_KEY)
  return v === 'light' || v === 'dark' ? v : null
}

export function initTheme(): void {
  const t = storedTheme() ?? (systemPrefersDark() ? 'dark' : 'light')
  if (t === 'dark') document.documentElement.classList.add(DARK_CLASS)
  else document.documentElement.classList.remove(DARK_CLASS)
}

const ThemeContext = createContext<{ theme: Theme; toggle: () => void }>({
  theme: 'light',
  toggle: () => {},
})

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [theme, setTheme] = useState<Theme>(() =>
    document.documentElement.classList.contains(DARK_CLASS) ? 'dark' : 'light',
  )

  useEffect(() => {
    if (theme === 'dark') document.documentElement.classList.add(DARK_CLASS)
    else document.documentElement.classList.remove(DARK_CLASS)
    localStorage.setItem(STORAGE_KEY, theme)
  }, [theme])

  return (
    <ThemeContext.Provider value={{ theme, toggle: () => setTheme((t) => (t === 'dark' ? 'light' : 'dark')) }}>
      {children}
    </ThemeContext.Provider>
  )
}

export function useTheme() {
  return useContext(ThemeContext)
}
