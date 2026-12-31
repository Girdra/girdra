import { afterEach, describe, expect, it, vi } from 'vitest'
import { api, ApiError } from '@/lib/api'
import { useAuth } from './useAuth'

describe('useAuth.load', () => {
  afterEach(() => vi.restoreAllMocks())

  it('ne journalise pas un 401, état normal d’un visiteur sans session', async () => {
    vi.spyOn(api, 'refresh').mockRejectedValue(new ApiError('Votre session a expiré.', 401))
    const error = vi.spyOn(console, 'error').mockImplementation(() => {})
    const auth = useAuth()

    await auth.load()

    expect(auth.user.value).toBeNull()
    expect(auth.loading.value).toBe(false)
    expect(error).not.toHaveBeenCalled()
  })

  it('journalise une vraie panne', async () => {
    vi.spyOn(api, 'refresh').mockRejectedValue(new ApiError('Service indisponible.', 503))
    const error = vi.spyOn(console, 'error').mockImplementation(() => {})
    const auth = useAuth()

    await auth.load()

    expect(auth.user.value).toBeNull()
    expect(error).toHaveBeenCalledOnce()
  })
})
