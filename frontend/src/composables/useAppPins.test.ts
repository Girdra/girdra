import { flushPromises } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const mocks = vi.hoisted(() => ({
  appPreferences: vi.fn(),
  updateAppPreferences: vi.fn(),
}))
vi.mock('@/lib/api', () => {
  class ApiError extends Error {
    constructor(
      message: string,
      readonly status: number,
    ) {
      super(message)
    }
  }
  return { ApiError, api: mocks }
})

const { ApiError } = await import('@/lib/api')
const { resetAppPinsForTest, useAppPins } = await import('./useAppPins')

describe('useAppPins', () => {
  beforeEach(() => {
    resetAppPinsForTest()
    mocks.appPreferences.mockReset()
    mocks.updateAppPreferences.mockReset()
  })

  it('lit les épingles du serveur une seule fois', async () => {
    mocks.appPreferences.mockResolvedValue({ version: 3, pinned: ['github', 'inconnue'] })
    const pins = useAppPins()
    useAppPins()
    await flushPromises()
    expect(mocks.appPreferences).toHaveBeenCalledTimes(1)
    expect(pins.pinned.value).toEqual(['github', 'inconnue'])
    expect(pins.apps.value.map((app) => app.id)).toEqual(['github'])
    expect(pins.isPinned('github')).toBe(true)
  })

  it('épingle avec la version lue puis adopte la réponse', async () => {
    mocks.appPreferences.mockResolvedValue({ version: 1, pinned: [] })
    mocks.updateAppPreferences.mockResolvedValue({ version: 2, pinned: ['github'] })
    const pins = useAppPins()
    await flushPromises()
    await pins.toggle('github')
    expect(mocks.updateAppPreferences).toHaveBeenCalledWith({ version: 1, pinned: ['github'] })
    expect(pins.pinned.value).toEqual(['github'])
    await pins.toggle('github')
    expect(mocks.updateAppPreferences).toHaveBeenLastCalledWith({ version: 2, pinned: [] })
  })

  it('relit et rejoue le changement sur un conflit de version', async () => {
    mocks.appPreferences
      .mockResolvedValueOnce({ version: 1, pinned: [] })
      .mockResolvedValueOnce({ version: 4, pinned: ['autre'] })
    mocks.updateAppPreferences
      .mockRejectedValueOnce(new ApiError('conflit', 409))
      .mockResolvedValueOnce({ version: 5, pinned: ['autre', 'github'] })
    const pins = useAppPins()
    await flushPromises()
    await pins.toggle('github')
    expect(mocks.updateAppPreferences).toHaveBeenLastCalledWith({
      version: 4,
      pinned: ['autre', 'github'],
    })
    expect(pins.pinned.value).toEqual(['autre', 'github'])
  })

  it('annule l’épingle et signale l’erreur si l’enregistrement échoue', async () => {
    mocks.appPreferences.mockResolvedValue({ version: 1, pinned: [] })
    mocks.updateAppPreferences.mockRejectedValue(new ApiError('Serveur indisponible', 503))
    const pins = useAppPins()
    await flushPromises()
    await pins.toggle('github')
    expect(pins.pinned.value).toEqual([])
    expect(pins.error.value).toBe('Serveur indisponible')
  })
})
