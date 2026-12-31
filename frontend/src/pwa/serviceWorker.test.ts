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

describe('cache du service worker', () => {
  it('ignore les API métier et les routes dynamiques qui ressemblent à des scripts', () => {
    const { handler, caches, fetch } = loadFetchHandler()

    expect(dispatchFetch(handler, '/api/v1/items')).toBeUndefined()
    expect(dispatchFetch(handler, '/private/user.js')).toBeUndefined()
    expect(caches.match).not.toHaveBeenCalled()
    expect(fetch).not.toHaveBeenCalled()
  })

  it('ne met pas en cache un asset authentifié', async () => {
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

  it('ne met pas en cache un asset marqué privé ou no-store', async () => {
    const { handler, cache } = loadFetchHandler(
      new Response('private asset', { headers: { 'Cache-Control': 'private, no-store' } }),
    )

    await dispatchFetch(handler, '/assets/user.js')
    await Promise.resolve()

    expect(cache.put).not.toHaveBeenCalled()
  })

  it('met en cache les seuls assets build publics et utilise le shell pour naviguer hors ligne', async () => {
    const { handler, cache, caches } = loadFetchHandler()

    await dispatchFetch(handler, '/assets/app.js')
    expect(cache.put).toHaveBeenCalledOnce()

    const navigation = dispatchFetch(handler, '/listes?listId=courses', new Headers(), 'navigate')
    await navigation
    expect(cache.put).toHaveBeenCalledOnce()
    expect(caches.match).toHaveBeenCalledOnce()
  })
})
