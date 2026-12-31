import { afterEach, vi } from 'vitest'
import { config } from '@vue/test-utils'
afterEach(() => vi.restoreAllMocks())
config.global.stubs = { RouterLink: { template: '<a><slot /></a>' } }
Object.defineProperty(window, 'matchMedia', {
  writable: true,
  value: vi.fn().mockImplementation(() => ({
    matches: false,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  })),
})

// jsdom n'implémente pas ces API utilisées par reka-ui (menus, popovers, listes).
class ResizeObserverStub {
  observe() {}
  unobserve() {}
  disconnect() {}
}
globalThis.ResizeObserver ??= ResizeObserverStub as unknown as typeof ResizeObserver
Element.prototype.hasPointerCapture ??= () => false
Element.prototype.setPointerCapture ??= () => {}
Element.prototype.releasePointerCapture ??= () => {}
Element.prototype.scrollIntoView ??= () => {}
