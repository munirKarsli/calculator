import { useCallback, useLayoutEffect, useState } from 'react'

export type Theme = 'light' | 'dark'

/** Theme preference key. The API key is never stored in localStorage. */
export const THEME_STORAGE_KEY = 'calculator.theme'

/** Canvas colors used for <meta name="theme-color"> (kept in sync with index.css). */
export const LIGHT_THEME_COLOR = '#9BE7A4'
export const DARK_THEME_COLOR = '#14321E'

function readInitialTheme(): Theme {
  try {
    const stored = localStorage.getItem(THEME_STORAGE_KEY)
    if (stored === 'light' || stored === 'dark') {
      return stored
    }
  } catch {
    // Storage can be unavailable (private mode, test stubs); fall back below.
  }
  try {
    if (typeof window.matchMedia === 'function' && window.matchMedia('(prefers-color-scheme: dark)').matches) {
      return 'dark'
    }
  } catch {
    // Ignore a throwing matchMedia implementation.
  }
  return 'light'
}

export interface UseThemeResult {
  theme: Theme
  toggleTheme: () => void
}

/**
 * Light/dark theme from design.md. Reads a stored preference first, then the
 * OS color-scheme preference, and defaults to light. The choice is applied to
 * <html data-theme> and persisted in localStorage; the API key stays in
 * sessionStorage only.
 */
export function useTheme(): UseThemeResult {
  const [theme, setTheme] = useState<Theme>(readInitialTheme)

  useLayoutEffect(() => {
    const root = document.documentElement
    root.dataset.theme = theme
    // Keep mobile browser chrome in sync with the canvas color.
    document
      .querySelector('meta[name="theme-color"]')
      ?.setAttribute('content', theme === 'dark' ? DARK_THEME_COLOR : LIGHT_THEME_COLOR)
    return () => {
      if (root.dataset.theme === theme) {
        delete root.dataset.theme
      }
    }
  }, [theme])

  const toggleTheme = useCallback(() => {
    setTheme((current) => {
      const next: Theme = current === 'dark' ? 'light' : 'dark'
      try {
        localStorage.setItem(THEME_STORAGE_KEY, next)
      } catch {
        // Theme still toggles in memory when storage is unavailable.
      }
      return next
    })
  }, [])

  return { theme, toggleTheme }
}
