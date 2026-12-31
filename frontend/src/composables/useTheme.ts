import { computed, ref, type Ref } from 'vue'

export type Theme = 'light' | 'dark'

export const THEME_STORAGE_KEY = 'theme'
const DARK_QUERY = '(prefers-color-scheme: dark)'
// Fallback values of --color-bg-app (light / dark) when the style sheets are not loaded.
const FALLBACK_THEME_COLOR: Record<Theme, string> = { light: '#FAFAFC', dark: '#0D1016' }

let state: Ref<Theme> | null = null

function storedTheme(): Theme | null {
  try {
    const value = localStorage.getItem(THEME_STORAGE_KEY)
    return value === 'dark' || value === 'light' ? value : null
  } catch {
    return null
  }
}

function systemPrefersDark(): boolean {
  return typeof matchMedia === 'function' && matchMedia(DARK_QUERY).matches
}

function apply(theme: Theme) {
  const root = document.documentElement
  root.classList.toggle('dark', theme === 'dark')
  const color = getComputedStyle(root).getPropertyValue('--color-bg-app').trim()
  const metas = document.querySelectorAll<HTMLMetaElement>('meta[name="theme-color"]')
  // A single tag stays active: that of the system preferences must not contradict the manual
  // choice.
  metas.forEach((meta, index) => {
    if (index === 0) {
      meta.removeAttribute('media')
      meta.content = color || FALLBACK_THEME_COLOR[theme]
    } else meta.remove()
  })
}

function ensureState(): Ref<Theme> {
  if (state) return state
  state = ref<Theme>(storedTheme() ?? (systemPrefersDark() ? 'dark' : 'light'))
  apply(state.value)
  if (typeof matchMedia === 'function') {
    matchMedia(DARK_QUERY).addEventListener?.('change', (event: MediaQueryListEvent) => {
      // Without a manual choice, the theme follows the system.
      if (storedTheme() || !state) return
      state.value = event.matches ? 'dark' : 'light'
      apply(state.value)
    })
  }
  return state
}

/** Applies the theme on load; to call before the application is mounted. */
export function initTheme() {
  ensureState()
}

/** Light / dark theme: choice stored in `localStorage`, otherwise the system preference. */
export function useTheme() {
  const theme = ensureState()
  const isDark = computed(() => theme.value === 'dark')

  function setTheme(next: Theme) {
    theme.value = next
    try {
      localStorage.setItem(THEME_STORAGE_KEY, next)
    } catch {
      // storage unavailable: the choice lasts for the session
    }
    apply(next)
  }

  return {
    theme,
    isDark,
    setTheme,
    toggleTheme: () => setTheme(theme.value === 'dark' ? 'light' : 'dark'),
  }
}

/** Resets the shared state (tests only). */
export function resetThemeForTests() {
  state = null
}
