import { expect, test } from '@playwright/test'

test('keeps an optimistic Board move visible while the replica publishes another item @bureau', async ({
  page,
}) => {
  await page.context().addInitScript(() => {
    ;(
      globalThis as typeof globalThis & { __GIRDRA_SYNC_REPLICA__?: boolean }
    ).__GIRDRA_SYNC_REPLICA__ = true
  })

  const statuses = [
    { id: 'todo', name: 'À faire', color: 'gray', group: 'active' },
    { id: 'doing', name: 'En cours', color: 'blue', group: 'active' },
    { id: 'done', name: 'Terminé', color: 'green', group: 'done' },
  ]
  const initialItems = [
    {
      id: 'item-1',
      listId: 'list-1',
      type: 'task',
      title: 'Carte déplacée',
      description: '',
      status: 'À faire',
      order: 1024,
      version: 1,
    },
    {
      id: 'item-2',
      listId: 'list-1',
      type: 'task',
      title: 'Autre carte',
      description: '',
      status: 'À faire',
      order: 2048,
      version: 1,
    },
    {
      id: 'item-3',
      listId: 'list-1',
      type: 'task',
      title: 'Déjà en cours',
      description: '',
      status: 'En cours',
      order: 1024,
      version: 1,
    },
  ]
  let serverItems = [...initialItems]
  let eventReady = false
  let itemListReads = 0
  let releaseStream = () => {}
  let notifyStreamStarted = () => {}
  let releaseBulkWrite = () => {}
  let notifyBulkWriteStarted = () => {}
  const streamGate = new Promise<void>((resolve) => {
    releaseStream = resolve
  })
  const bulkWriteGate = new Promise<void>((resolve) => {
    releaseBulkWrite = resolve
  })
  const streamStarted = new Promise<void>((resolve) => {
    notifyStreamStarted = resolve
  })
  const bulkWriteStarted = new Promise<void>((resolve) => {
    notifyBulkWriteStarted = resolve
  })
  const rawKey = btoa(String.fromCharCode(...new Uint8Array(32).fill(41)))
    .replace(/\+/g, '-')
    .replace(/\//g, '_')
    .replace(/=+$/, '')

  await page.route('**/*', async (route) => {
    const request = route.request()
    const url = new URL(request.url())
    if (!url.pathname.startsWith('/api/')) return route.continue()
    if (url.pathname === '/api/auth/refresh')
      return route.fulfill({ status: 200, json: { accessToken: 'replica-dnd-e2e' } })
    if (url.pathname === '/api/auth/session')
      return route.fulfill({
        status: 200,
        json: { authenticated: true, email: 'replica-dnd@girdra.test', name: 'Replica DnD' },
      })
    if (url.pathname === '/api/v1/sync/cache-key')
      return route.fulfill({
        status: 200,
        json: {
          key: rawKey,
          keyId: 'replica-dnd-key-v1',
          algorithm: 'HKDF-SHA-256/AES-GCM-256',
        },
        headers: { 'Cache-Control': 'no-store' },
      })
    if (url.pathname === '/api/v1/sync/snapshot')
      return route.fulfill({
        status: 200,
        json: { workspaceId: 'space-1', cursor: 0, items: serverItems },
        headers: { ETag: '"dnd-0"', 'Cache-Control': 'no-store' },
      })
    if (url.pathname === '/api/v1/sync/events/stream') {
      notifyStreamStarted()
      await streamGate
      eventReady = true
      serverItems = serverItems.map((item) =>
        item.id === 'item-2' ? { ...item, title: 'Autre carte synchronisée', version: 2 } : item,
      )
      const event = {
        workspaceId: 'space-1',
        seq: 1,
        entity: 'item',
        entityId: 'item-2',
        version: 2,
        op: 'updated',
        occurredAt: '2026-01-01T00:00:00Z',
      }
      return route.fulfill({
        status: 200,
        contentType: 'text/event-stream',
        body: `id: 1\nevent: journal\ndata: ${JSON.stringify(event)}\n\n`,
      })
    }
    if (url.pathname === '/api/v1/sync/events') {
      const after = Number(url.searchParams.get('after') ?? '0')
      const events = eventReady
        ? [
            {
              id: 'event-1',
              workspaceId: 'space-1',
              seq: 1,
              entity: 'item',
              entityId: 'item-2',
              version: 2,
              op: 'updated',
              occurredAt: '2026-01-01T00:00:00Z',
            },
          ].filter((event) => event.seq > after)
        : []
      return route.fulfill({ status: 200, json: { events, headSeq: eventReady ? 1 : 0 } })
    }
    if (url.pathname === '/api/v1/items/bulk-update' && request.method() === 'POST') {
      notifyBulkWriteStarted()
      await bulkWriteGate
      const body = request.postDataJSON() as {
        items: Array<{ id: string; order?: number }>
        changes: Record<string, unknown>
      }
      const results = body.items.map((target) => {
        const current = serverItems.find((item) => item.id === target.id)!
        const saved = {
          ...current,
          ...body.changes,
          ...(target.order !== undefined ? { order: target.order } : {}),
          version: current.version + 1,
        }
        serverItems = serverItems.map((item) => (item.id === saved.id ? saved : item))
        return {
          id: saved.id,
          version: saved.version,
          order: saved.order,
          completedAt: null,
        }
      })
      return route.fulfill({ status: 200, json: { items: results } })
    }
    const itemRoute = url.pathname.match(/^\/api\/v1\/items\/([^/]+)$/)
    if (itemRoute) {
      const found = serverItems.find((item) => item.id === itemRoute[1])
      return found
        ? route.fulfill({ status: 200, json: found })
        : route.fulfill({ status: 404, json: { message: 'not found' } })
    }
    if (url.pathname === '/api/v1/items') {
      itemListReads += 1
      return route.fulfill({ status: 200, json: serverItems })
    }
    if (url.pathname === '/api/v1/lists')
      return route.fulfill({
        status: 200,
        json: [
          {
            id: 'list-1',
            ownerId: 'replica-dnd@girdra.test',
            name: 'Board sync',
            description: '',
            domain: 'tasks',
            icon: '',
            color: '',
            visibility: 'private',
            statuses,
            commands: [],
            spaceId: 'space-1',
            version: 1,
          },
        ],
      })
    if (url.pathname === '/api/v1/spaces')
      return route.fulfill({
        status: 200,
        json: [
          {
            id: 'space-1',
            ownerId: 'replica-dnd@girdra.test',
            name: 'Espace sync',
            description: '',
            icon: '',
            color: '',
            order: 1,
            version: 1,
          },
        ],
      })
    if (
      url.pathname === '/api/v1/folders' ||
      url.pathname === '/api/v1/dashboards' ||
      url.pathname === '/api/v1/saved-views'
    )
      return route.fulfill({ status: 200, json: [] })
    return route.fulfill({ status: 200, json: [] })
  })

  try {
    await page.goto('/listes?listId=list-1')
    await page.getByRole('tab', { name: 'Board' }).click()
    const column = (name: string) => page.getByRole('region', { name: `Colonne ${name}` })
    const source = column('À faire')
    const target = column('En cours')
    await expect(source.locator('[data-dnd-id="item-1"]')).toBeVisible()
    await streamStarted

    const card = source.locator('[data-dnd-id="item-1"]')
    await card.focus()
    await page.keyboard.press('Space')
    await page.keyboard.press('ArrowRight')
    await page.keyboard.press('Space')

    await bulkWriteStarted
    await expect(target.locator('[data-dnd-id="item-1"]')).toBeVisible()
    const initialListReads = itemListReads
    releaseStream()
    await expect(source.locator('[data-dnd-id="item-2"]')).toContainText('Autre carte synchronisée')
    await expect(target.locator('[data-dnd-id="item-1"]')).toBeVisible()
    await expect(source.locator('[data-dnd-id="item-1"]')).toHaveCount(0)
    expect(itemListReads).toBe(initialListReads)

    releaseBulkWrite()
    await expect(target.locator('[data-dnd-id="item-1"]')).toBeVisible()
    await expect
      .poll(() => serverItems.find((item) => item.id === 'item-1')?.status)
      .toBe('En cours')
  } finally {
    releaseStream()
    releaseBulkWrite()
  }
})
