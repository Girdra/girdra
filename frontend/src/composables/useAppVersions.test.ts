import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useAppVersions } from './useAppVersions'

const mocks = vi.hoisted(() => ({ health: vi.fn() }))
vi.mock('@/lib/api', () => ({ api: { health: mocks.health } }))

beforeEach(() => {
  mocks.health.mockReset()
})

describe('useAppVersions', () => {
  it('lit la version de l’API annoncée par /health', async () => {
    mocks.health.mockResolvedValue({ status: 'ok', service: 'girdra-api', version: ' 1a2b3c4 ' })
    const versions = useAppVersions()
    await versions.load()
    expect(versions.api.value).toBe('1a2b3c4')
    expect(versions.state.value).toBe('ready')
    expect(versions.front).toBe('dev')
    expect(versions.mismatch.value).toBe(false)
  })

  it('reste indisponible si l’API ne publie pas de version', async () => {
    mocks.health.mockResolvedValue({ status: 'ok', service: 'girdra-api' })
    const versions = useAppVersions()
    await versions.load()
    expect(versions.api.value).toBeNull()
    expect(versions.state.value).toBe('unavailable')
  })

  it('reste indisponible si l’API est injoignable', async () => {
    mocks.health.mockRejectedValue(new Error('réseau'))
    const versions = useAppVersions()
    await versions.load()
    expect(versions.api.value).toBeNull()
    expect(versions.state.value).toBe('unavailable')
  })
})
