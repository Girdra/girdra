import { beforeEach, describe, expect, it, vi } from 'vitest'
import { resetThemeForTests, THEME_STORAGE_KEY, useTheme } from './useTheme'

function mockSystem(dark: boolean) {
  const listeners: Array<(event: MediaQueryListEvent) => void> = []
  window.matchMedia = vi.fn().mockImplementation(() => ({
    matches: dark,
    addEventListener: (_: string, listener: (event: MediaQueryListEvent) => void) =>
      listeners.push(listener),
    removeEventListener: vi.fn(),
  }))
  return (matches: boolean) => listeners.forEach((listener) => listener({ matches } as never))
}

beforeEach(() => {
  localStorage.clear()
  document.documentElement.className = ''
  document.head.innerHTML = '<meta name="theme-color" content="#000000" />'
  resetThemeForTests()
})

describe('useTheme', () => {
  it('suit la préférence système quand aucun choix n’est mémorisé', () => {
    mockSystem(true)
    const { theme, isDark } = useTheme()
    expect(theme.value).toBe('dark')
    expect(isDark.value).toBe(true)
    expect(document.documentElement.classList.contains('dark')).toBe(true)
  })

  it('privilégie le choix mémorisé sur la préférence système', () => {
    mockSystem(true)
    localStorage.setItem(THEME_STORAGE_KEY, 'light')
    const { theme } = useTheme()
    expect(theme.value).toBe('light')
    expect(document.documentElement.classList.contains('dark')).toBe(false)
  })

  it('mémorise le choix, applique la classe et met à jour theme-color', () => {
    mockSystem(false)
    const { toggleTheme, theme } = useTheme()
    expect(theme.value).toBe('light')
    toggleTheme()
    expect(theme.value).toBe('dark')
    expect(localStorage.getItem(THEME_STORAGE_KEY)).toBe('dark')
    expect(document.documentElement.classList.contains('dark')).toBe(true)
    expect(document.querySelector('meta[name="theme-color"]')?.getAttribute('content')).toBe(
      '#0D1016',
    )
    toggleTheme()
    expect(localStorage.getItem(THEME_STORAGE_KEY)).toBe('light')
    expect(document.documentElement.classList.contains('dark')).toBe(false)
  })

  it('ignore une valeur mémorisée invalide', () => {
    mockSystem(false)
    localStorage.setItem(THEME_STORAGE_KEY, 'sepia')
    expect(useTheme().theme.value).toBe('light')
  })

  it('suit les changements du système tant que l’utilisateur n’a pas choisi', () => {
    const changeSystem = mockSystem(false)
    const { theme, setTheme } = useTheme()
    changeSystem(true)
    expect(theme.value).toBe('dark')
    setTheme('light')
    changeSystem(true)
    expect(theme.value).toBe('light')
  })

  it('partage un seul état entre les appels', () => {
    mockSystem(false)
    const first = useTheme()
    const second = useTheme()
    first.setTheme('dark')
    expect(second.isDark.value).toBe(true)
  })
})
