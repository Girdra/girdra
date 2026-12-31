import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'
import { describe, expect, it, vi } from 'vitest'

const workerSource = readFileSync('public/sw.js', 'utf8')

function loadFetchHandler(fetchResponse = new Response('asset')) {
  const listeners = new Map<string, (event: never) => void>()
  const cache = { addAll: vi.fn(), put: vi.fn() }
  const caches = {
    match: vi.fn(async () => undefined),
    open: vi.fn(async () => cache),
  }
  const fetch = vi.fn(async () => fetchResponse)
  const self = {
    location: { origin: 'https://girdra.test' },
    addEventListener: vi.fn((name: string, handler: (event: never) => void) =>
      listeners.set(name, handler),
    ),
    skipWaiting: vi.fn(),
    clients: { claim: vi.fn() },
  }
  runInNewContext(workerSource, { self, URL, caches, fetch, Response })
  return { handler: listeners.get('fetch')!, cache, caches, fetch }
}

function dispatchFetch(
  handler: (event: never) => void,
  url: string,
  headers = new Headers(),
  mode: RequestMode = 'cors',
) {
  let response: Promise<Response> | undefined
  handler({
    request: { method: 'GET', url: `https://girdra.test${url}`, mode, headers },
    respondWith: (value: Promise<Response>) => (response = value),
  } as never)
  return response
}

describe('cache of the service worker', () => {
  it('ignores the business API and the dynamic routes that look like scripts', () => {
    const { handler, caches, fetch } = loadFetchHandler()

    expect(dispatchFetch(handler, '/api/v1/items')).toBeUndefined()
    expect(dispatchFetch(handler, '/private/user.js')).toBeUndefined()
    expect(caches.match).not.toHaveBeenCalled()
    expect(fetch).not.toHaveBeenCalled()
  })

  it('does not cache an authenticated asset', async () => {
    const { handler, cache } = loadFetchHandler(new Response('asset'))
    const response = dispatchFetch(
      handler,
      '/assets/user.js',
      new Headers({ Authorization: 'Bearer token' }),
    )
    await response
    await Promise.resolve()

    expect(cache.put).not.toHaveBeenCalled()
  })

  it('does not cache an asset marked private or no-store', async () => {
    const { handler, cache } = loadFetchHandler(
      new Response('private asset', { headers: { 'Cache-Control': 'private, no-store' } }),
    )

    await dispatchFetch(handler, '/assets/user.js')
    await Promise.resolve()

    expect(cache.put).not.toHaveBeenCalled()
  })

  it('only caches the public build assets and uses the shell to navigate offline', async () => {
    const { handler, cache, caches } = loadFetchHandler()

    await dispatchFetch(handler, '/assets/app.js')
    expect(cache.put).toHaveBeenCalledOnce()

    const navigation = dispatchFetch(handler, '/lists?listId=groceries', new Headers(), 'navigate')
    await navigation
    expect(cache.put).toHaveBeenCalledOnce()
    expect(caches.match).toHaveBeenCalledOnce()
  })
})
