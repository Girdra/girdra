const FALLBACK_ROUTE = '/notifications'
const SHELL_CACHE = 'girdra-shell-v1'

function isStaticAsset(pathname) {
  return (
    pathname.startsWith('/assets/') ||
    pathname === '/favicon.png' ||
    pathname === '/manifest.webmanifest'
  )
}

function mayCache(request, response) {
  const cacheControl = response.headers.get('Cache-Control') ?? ''
  return (
    response.ok &&
    !request.headers.has('Authorization') &&
    !/\b(?:private|no-store)\b/i.test(cacheControl)
  )
}

function safeRoute(value) {
  if (typeof value !== 'string' || !value.startsWith('/') || value.startsWith('//'))
    return FALLBACK_ROUTE
  try {
    const url = new URL(value, self.location.origin)
    return url.origin === self.location.origin
      ? `${url.pathname}${url.search}${url.hash}`
      : FALLBACK_ROUTE
  } catch {
    return FALLBACK_ROUTE
  }
}

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches
      .open(SHELL_CACHE)
      .then((cache) => cache.addAll(['/', '/manifest.webmanifest']))
      .catch(() => undefined)
      .then(() => self.skipWaiting()),
  )
})
self.addEventListener('activate', (event) => event.waitUntil(self.clients.claim()))

self.addEventListener('fetch', (event) => {
  const request = event.request
  const url = new URL(request.url)
  if (
    request.method !== 'GET' ||
    url.origin !== self.location.origin ||
    url.pathname.startsWith('/api/') ||
    url.pathname.startsWith('/auth/')
  )
    return

  if (request.mode === 'navigate') {
    event.respondWith(
      fetch(request)
        .then((response) => response)
        .catch(async () => (await caches.match(request)) ?? (await caches.match('/'))),
    )
    return
  }

  if (isStaticAsset(url.pathname)) {
    event.respondWith(
      caches.match(request).then(
        (cached) =>
          cached ??
          fetch(request, { redirect: 'error' }).then((response) => {
            if (mayCache(request, response))
              void caches.open(SHELL_CACHE).then((cache) => cache.put(request, response.clone()))
            return response
          }),
      ),
    )
  }
})

self.addEventListener('push', (event) => {
  let payload = {}
  try {
    payload = event.data?.json() ?? {}
  } catch {
    payload = {}
  }
  const title = typeof payload.title === 'string' ? payload.title : 'Girdra'
  const body =
    typeof payload.body === 'string' ? payload.body : 'Une nouvelle notification est disponible.'
  const route = safeRoute(payload.route)
  event.waitUntil(
    self.registration.showNotification(title, {
      body,
      tag: typeof payload.type === 'string' ? payload.type : 'girdra-notification',
      data: { route },
    }),
  )
})

self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  const route = safeRoute(event.notification.data?.route)
  const target = new URL(route, self.location.origin).href
  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then(async (clients) => {
      const existing = clients.find((client) => new URL(client.url).origin === self.location.origin)
      if (existing) {
        await existing.focus()
        if ('navigate' in existing) await existing.navigate(target)
      } else {
        await self.clients.openWindow(target)
      }
    }),
  )
})
