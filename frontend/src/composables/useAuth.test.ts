import { afterEach, describe, expect, it, vi } from 'vitest'
import { api, ApiError } from '@/lib/api'
import { useAuth } from './useAuth'

describe('useAuth.load', () => {
  afterEach(() => vi.restoreAllMocks())

  it('does not log a 401, the normal state of a visitor without a session', async () => {
    vi.spyOn(api, 'refresh').mockRejectedValue(new ApiError('Your session has expired.', 401))
    const error = vi.spyOn(console, 'error').mockImplementation(() => {})
    const auth = useAuth()

    await auth.load()

    expect(auth.user.value).toBeNull()
    expect(auth.loading.value).toBe(false)
    expect(error).not.toHaveBeenCalled()
  })

  it('logs a real failure', async () => {
    vi.spyOn(api, 'refresh').mockRejectedValue(new ApiError('Service unavailable.', 503))
    const error = vi.spyOn(console, 'error').mockImplementation(() => {})
    const auth = useAuth()

    await auth.load()

    expect(auth.user.value).toBeNull()
    expect(error).toHaveBeenCalledOnce()
  })
})
