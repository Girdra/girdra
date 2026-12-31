import { computed, ref, type Ref } from 'vue'

export type Theme = 'light' | 'dark'

export const THEME_STORAGE_KEY = 'theme'
const DARK_QUERY = '(prefers-color-scheme: dark)'
// Valeurs de repli de --color-bg-app (clair / sombre) quand les feuilles de style ne sont pas chargées.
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
  // Une seule balise reste active : celle des préférences système ne doit pas contredire le choix manuel.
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
      // Sans choix manuel, le thème suit le système.
      if (storedTheme() || !state) return
      state.value = event.matches ? 'dark' : 'light'
      apply(state.value)
    })
  }
  return state
}

/** Applique le thème au chargement ; à appeler avant le montage de l'application. */
export function initTheme() {
  ensureState()
}

/** Thème clair / sombre : choix mémorisé dans `localStorage`, à défaut préférence système. */
export function useTheme() {
  const theme = ensureState()
  const isDark = computed(() => theme.value === 'dark')

  function setTheme(next: Theme) {
    theme.value = next
    try {
      localStorage.setItem(THEME_STORAGE_KEY, next)
    } catch {
      // stockage indisponible : le choix vaut pour la session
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

/** Réinitialise l'état partagé (tests uniquement). */
export function resetThemeForTests() {
  state = null
}
