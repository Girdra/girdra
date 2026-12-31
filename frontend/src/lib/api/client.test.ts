import { afterEach, describe, expect, it, vi } from 'vitest'
import { ApiError, downloadBlob, friendlyMessage, request, STALE_MESSAGE } from './client'
import { notificationText, serverMessage } from './messages'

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

describe('readable error messages', () => {
  it('never shows an HTTP code or a technical text', () => {
    for (const status of [0, 401, 403, 404, 413, 429, 500, 502, 503]) {
      const message = friendlyMessage(status, 'internal server error: nil pointer')
      expect(message).not.toMatch(/HTTP|nil pointer|internal|undefined|TypeError/i)
      expect(message.length).toBeGreaterThan(10)
    }
    expect(friendlyMessage(409)).toBe(STALE_MESSAGE)
  })

  it('uses a translated stable code and falls back to the server detail for an unknown code', () => {
    expect(friendlyMessage(422, 'server fallback', 'invalid_data')).toContain(
      'Some information is not valid',
    )
    expect(friendlyMessage(422, 'The name is already used.', 'unknown_code')).toBe(
      'The name is already used.',
    )
    expect(
      friendlyMessage(422, 'Invalid checklist ID', 'server_detail', {
        detail: 'Invalid checklist ID',
      }),
    ).toBe('Invalid checklist ID')
    expect(friendlyMessage(422)).toContain('is not valid')
    expect(friendlyMessage(400, 'Validation failed', 'invalid_data')).toContain(
      'Some information is not valid',
    )
  })

  it('translates structured messages shown outside the HTTP error path', () => {
    expect(serverMessage({ code: 'invalid_data', message: 'fallback' })).toContain(
      'Some information is not valid',
    )
    expect(serverMessage({ code: 'unknown_code', message: 'The server detail' })).toBe(
      'The server detail',
    )
    expect(
      notificationText('assigned_by', 'body', { member: 'Alex', item: 'Review' }, 'fallback'),
    ).toBe('Alex assigned “Review” to you.')
    expect(notificationText(undefined, 'body', {}, 'Written by a person')).toBe(
      'Written by a person',
    )
  })

  it('translates an error answer of the server', async () => {
    respond(500, { detail: 'panic: runtime error' })
    await expect(request('/v1/items')).rejects.toMatchObject({
      status: 500,
      message: expect.stringContaining('Try again'),
    })
    respond(409, { detail: 'conflict' })
    await expect(request('/v1/items')).rejects.toMatchObject({
      status: 409,
      message: STALE_MESSAGE,
    })
    respond(422, { code: 'invalid_data', detail: 'Invalid interval' })
    await expect(request('/v1/items')).rejects.toMatchObject({
      status: 422,
      message: expect.stringContaining('Some information is not valid'),
    })
  })

  it('shows the specific detail of a domain error wrapped in the validation sentinel', async () => {
    respond(422, {
      code: 'server_detail',
      detail: 'invalid or duplicate checklist ID',
      params: { detail: 'invalid or duplicate checklist ID' },
    })
    await expect(request('/v1/items/item-1', { method: 'PUT', body: '{}' })).rejects.toMatchObject({
      status: 422,
      message: 'invalid or duplicate checklist ID',
    })
  })

  it('turns a network failure into a readable error with status 0', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')))
    const error = await request('/v1/items').catch((cause: unknown) => cause)
    expect(error).toBeInstanceOf(ApiError)
    expect(error).toMatchObject({
      status: 0,
      message: expect.stringContaining('Could not connect'),
    })
    expect((error as Error).message).not.toContain('Failed to fetch')
  })

  it.each(['/auth/password/login', '/auth/passkeys/login/verify'])(
    'leaves refused credentials to the sign-in page: %s',
    async (path) => {
      respond(401, { detail: 'Wrong email address or password.' })
      const required = vi.fn()
      window.addEventListener('girdra-auth-required', required)
      await expect(request(path, { method: 'POST' })).rejects.toMatchObject({ status: 401 })
      window.removeEventListener('girdra-auth-required', required)
      expect(fetch).toHaveBeenCalledOnce()
      expect(required).not.toHaveBeenCalled()
    },
  )

  it('downloads a binary with the refreshed token after a 401', async () => {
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
