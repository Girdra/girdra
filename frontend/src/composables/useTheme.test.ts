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
  it('follows the system preference when no choice is stored', () => {
    mockSystem(true)
    const { theme, isDark } = useTheme()
    expect(theme.value).toBe('dark')
    expect(isDark.value).toBe(true)
    expect(document.documentElement.classList.contains('dark')).toBe(true)
  })

  it('prefers the stored choice to the system preference', () => {
    mockSystem(true)
    localStorage.setItem(THEME_STORAGE_KEY, 'light')
    const { theme } = useTheme()
    expect(theme.value).toBe('light')
    expect(document.documentElement.classList.contains('dark')).toBe(false)
  })

  it('stores the choice, applies the class and updates theme-color', () => {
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

  it('ignores an invalid stored value', () => {
    mockSystem(false)
    localStorage.setItem(THEME_STORAGE_KEY, 'sepia')
    expect(useTheme().theme.value).toBe('light')
  })

  it('follows the changes of the system until the user chooses', () => {
    const changeSystem = mockSystem(false)
    const { theme, setTheme } = useTheme()
    changeSystem(true)
    expect(theme.value).toBe('dark')
    setTheme('light')
    changeSystem(true)
    expect(theme.value).toBe('light')
  })

  it('shares a single state between the calls', () => {
    mockSystem(false)
    const first = useTheme()
    const second = useTheme()
    first.setTheme('dark')
    expect(second.isDark.value).toBe(true)
  })
})
