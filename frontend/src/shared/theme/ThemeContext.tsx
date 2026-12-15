import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import {
  DEFAULT_THEME,
  getThemeConfig,
  normalizeThemeId,
  themeConfigs,
  type ThemeConfig,
  type ThemeType,
} from './types'

interface ThemeContextValue {
  theme: ThemeType
  themeConfig: ThemeConfig
  isDark: boolean
  setTheme: (theme: ThemeType | string) => void
  cycleTheme: () => void
}

const ThemeContext = createContext<ThemeContextValue | undefined>(undefined)

const THEME_STORAGE_KEY = 'app-theme'

interface ThemeProviderProps {
  children: ReactNode
  defaultTheme?: ThemeType
}

export function ThemeProvider({ children, defaultTheme = DEFAULT_THEME }: ThemeProviderProps) {
  const [theme, setThemeState] = useState<ThemeType>(() => {
    try {
      const saved = localStorage.getItem(THEME_STORAGE_KEY)
      if (saved) return normalizeThemeId(saved)
    } catch {
      // ignore storage errors
    }
    return defaultTheme
  })

  const setTheme = useCallback((next: ThemeType | string) => {
    const normalized = normalizeThemeId(next)
    setThemeState(normalized)
    try {
      localStorage.setItem(THEME_STORAGE_KEY, normalized)
    } catch {
      // ignore storage errors
    }
  }, [])

  const cycleTheme = useCallback(() => {
    setThemeState((current) => {
      const idx = themeConfigs.findIndex((item) => item.id === current)
      const next = themeConfigs[(idx + 1) % themeConfigs.length].id
      try {
        localStorage.setItem(THEME_STORAGE_KEY, next)
      } catch {
        // ignore storage errors
      }
      return next
    })
  }, [])

  const themeConfig = useMemo(() => getThemeConfig(theme), [theme])
  const isDark = themeConfig.mode === 'dark'

  useEffect(() => {
    const root = document.documentElement
    root.setAttribute('data-palette', theme)
    root.setAttribute('data-theme', themeConfig.mode)
    root.classList.toggle('dark', isDark)
    root.style.colorScheme = themeConfig.mode
  }, [theme, themeConfig.mode, isDark])

  const value = useMemo<ThemeContextValue>(
    () => ({ theme, themeConfig, isDark, setTheme, cycleTheme }),
    [theme, themeConfig, isDark, setTheme, cycleTheme],
  )

  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>
}

export function useTheme() {
  const context = useContext(ThemeContext)
  if (!context) {
    throw new Error('useTheme must be used within a ThemeProvider')
  }
  return context
}
