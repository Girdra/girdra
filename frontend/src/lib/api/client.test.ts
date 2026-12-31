import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, downloadBlob, friendlyMessage, request, STALE_MESSAGE } from './client'

afterEach(() => vi.unstubAllGlobals())

const respond = (status: number, body: unknown = {}) =>
  vi.stubGlobal(
    'fetch',
    vi.fn().mockResolvedValue(
      new Response(JSON.stringify(body), {
        status,
        headers: { 'Content-Type': 'application/json' },
      }),
    ),
  )

describe('messages d’erreur lisibles', () => {
  it('ne montre jamais un code HTTP ni un texte technique', () => {
    for (const status of [0, 401, 403, 404, 413, 429, 500, 502, 503]) {
      const message = friendlyMessage(status, 'internal server error: nil pointer')
      expect(message).not.toMatch(/HTTP|nil pointer|internal|undefined|TypeError/i)
      expect(message.length).toBeGreaterThan(10)
    }
    expect(friendlyMessage(409)).toBe(STALE_MESSAGE)
  })

  it('garde le message du serveur pour une validation métier, sauf message générique', () => {
    expect(friendlyMessage(422, 'Le nom est déjà utilisé.')).toBe('Le nom est déjà utilisé.')
    expect(friendlyMessage(422, 'validation failed')).toContain('ne sont pas valides')
    expect(friendlyMessage(400)).toContain('ne sont pas valides')
  })

  it('traduit une réponse d’erreur du serveur', async () => {
    respond(500, { detail: 'panic: runtime error' })
    await expect(request('/v1/items')).rejects.toMatchObject({
      status: 500,
      message: expect.stringContaining('Réessayez'),
    })
    respond(409, { detail: 'conflict' })
    await expect(request('/v1/items')).rejects.toMatchObject({
      status: 409,
      message: STALE_MESSAGE,
    })
    respond(422, { detail: 'Intervalle invalide' })
    await expect(request('/v1/items')).rejects.toMatchObject({
      status: 422,
      message: 'Intervalle invalide',
    })
  })

  it('transforme un échec réseau en erreur lisible de statut 0', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')))
    const error = await request('/v1/items').catch((cause: unknown) => cause)
    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({
      status: 0,
      message: expect.stringContaining('Connexion impossible'),
    })
    expect((error as Error).message).not.toContain('Failed to fetch')
  })

  it.each(['/auth/password/login', '/auth/passkeys/login/verify'])(
    'laisse un refus d’identifiants à la page de connexion : %s',
    async (path) => {
      respond(401, { detail: 'Adresse e-mail ou mot de passe incorrect.' })
      const required = vi.fn()
      window.addEventListener('girdra-auth-required', required)
      await expect(request(path, { method: 'POST' })).rejects.toMatchObject({ status: 401 })
      window.removeEventListener('girdra-auth-required', required)
      expect(fetch).toHaveBeenCalledOnce()
      expect(required).not.toHaveBeenCalled()
    },
  )

  it('télécharge un binaire avec le jeton rafraîchi après un 401', async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ detail: 'unauthorized' }), {
          status: 401,
          headers: { 'Content-Type': 'application/json' },
        }),
      )
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ accessToken: 'fresh-token' }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        }),
      )
      .mockResolvedValueOnce(
        new Response('attachment bytes', {
          status: 200,
          headers: { 'Content-Type': 'image/jpeg' },
        }),
      )
    vi.stubGlobal('fetch', fetchMock)

    const result = await downloadBlob('/v1/attachments/file/preview')

    expect(await result.text()).toBe('attachment bytes')
    expect(fetchMock).toHaveBeenCalledTimes(3)
    const retryHeaders = new Headers(fetchMock.mock.calls[2]?.[1]?.headers)
    expect(retryHeaders.get('Authorization')).toBe('Bearer fresh-token')
  })
})
