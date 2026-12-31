import { expect, test, type Page } from '@playwright/test'

test('shares the workspace stream and applies item events without rereading the list', async ({
  page,
}) => {
  const context = page.context()
  await context.addInitScript(() => {
    ;(
      globalThis as typeof globalThis & { __GIRDRA_SYNC_REPLICA__?: boolean }
    ).__GIRDRA_SYNC_REPLICA__ = true
  })

  const initialItem = {
    id: 'item-1',
    listId: 'list-1',
    type: 'task',
    title: 'Valeur initiale',
    description: 'Description déjà lue par REST',
    status: 'À faire',
    order: 1,
    version: 1,
  }
  let currentItem = initialItem
  let eventReady = false
  let recoveryReady = false
  let activeStreams = 0
  let maxActiveStreams = 0
  let streamRequests = 0
  let itemListReads = 0
  let itemWrites = 0
  let workspaceListReads = 0
  let fieldReads = 0
  let releaseFirstStream = () => {}
  let notifyStreamStarted = () => {}
  let releaseSecondListRead = () => {}
  let notifySecondListReadStarted = () => {}
  let secondTab: Page | undefined
  let secondListReadFinished = false
  const streamGate = new Promise<void>((resolve) => {
    releaseFirstStream = resolve
  })
  const secondListReadGate = new Promise<void>((resolve) => {
    releaseSecondListRead = resolve
  })
  const secondListReadStarted = new Promise<void>((resolve) => {
    notifySecondListReadStarted = resolve
  })
  const streamStarted = new Promise<void>((resolve) => {
    notifyStreamStarted = resolve
  })
  const rawKey = btoa(String.fromCharCode(...new Uint8Array(32).fill(23)))
    .replace(/\+/g, '-')
    .replace(/\//g, '_')
    .replace(/=+$/, '')
  const journalEvent = (seq: number, version: number) => ({
    workspaceId: 'space-1',
    seq,
    entity: 'item',
    entityId: 'item-1',
    version,
    op: 'updated',
    occurredAt: '2026-01-01T00:00:00Z',
  })

  await context.route('**/*', async (route) => {
    const url = new URL(route.request().url())
    if (!url.pathname.startsWith('/api/')) return route.continue()
    if (url.pathname === '/api/auth/refresh')
      return route.fulfill({ status: 200, json: { accessToken: 'replica-e2e' } })
    if (url.pathname === '/api/auth/session')
      return route.fulfill({
        status: 200,
        json: { authenticated: true, email: 'replica@girdra.test', name: 'Replica test' },
      })
    if (url.pathname === '/api/v1/sync/cache-key')
      return route.fulfill({
        status: 200,
        json: {
          key: rawKey,
          keyId: 'replica-key-v1',
          algorithm: 'HKDF-SHA-256/AES-GCM-256',
        },
        headers: { 'Cache-Control': 'no-store' },
      })
    if (url.pathname === '/api/v1/sync/snapshot')
      return route.fulfill({
        status: 200,
        json: {
          workspaceId: 'space-1',
          cursor: 0,
          items: [{ ...initialItem, description: '' }],
        },
        headers: { ETag: '"0"', 'Cache-Control': 'no-store' },
      })
    if (url.pathname === '/api/v1/sync/events/stream') {
      streamRequests += 1
      activeStreams += 1
      maxActiveStreams = Math.max(maxActiveStreams, activeStreams)
      notifyStreamStarted()
      if (streamRequests === 1) {
        await streamGate
        eventReady = true
        currentItem = { ...currentItem, title: 'Titre modifié en temps réel', version: 3 }
        const body =
          `id: 1\nevent: journal\ndata: ${JSON.stringify(journalEvent(1, 2))}\n\n` +
          `id: 2\nevent: journal\ndata: ${JSON.stringify(journalEvent(2, 3))}\n\n`
        await route.fulfill({
          status: 200,
          contentType: 'text/event-stream',
          body,
        })
      } else if (recoveryReady) {
        const body = `id: 3\nevent: journal\ndata: ${JSON.stringify(journalEvent(3, 4))}\n\n`
        await route.fulfill({
          status: 200,
          contentType: 'text/event-stream',
          body,
        })
      } else {
        await route.fulfill({ status: 503, body: 'Reconnect after test event.' })
      }
      activeStreams -= 1
      return
    }
    if (url.pathname === '/api/v1/sync/events') {
      const after = Number(url.searchParams.get('after') ?? '0')
      const events = [
        ...(eventReady ? [{ id: 'event-1', ...journalEvent(1, 2) }] : []),
        ...(eventReady ? [{ id: 'event-2', ...journalEvent(2, 3) }] : []),
        ...(recoveryReady ? [{ id: 'event-3', ...journalEvent(3, 4) }] : []),
      ].filter((event) => event.seq > after)
      return route.fulfill({
        status: 200,
        json: { events, headSeq: recoveryReady ? 3 : eventReady ? 2 : 0 },
      })
    }
    if (url.pathname === '/api/v1/items/item-1' && route.request().method() === 'PUT') {
      itemWrites += 1
      const changes = route.request().postDataJSON() as Partial<typeof initialItem>
      currentItem = { ...currentItem, ...changes, version: currentItem.version + 1 }
      return route.fulfill({ status: 200, json: currentItem })
    }
    if (url.pathname === '/api/v1/items/item-1')
      return route.fulfill({ status: 200, json: currentItem })
    if (url.pathname === '/api/v1/items') {
      itemListReads += 1
      if (secondTab && route.request().frame().page() === secondTab) {
        notifySecondListReadStarted()
        await secondListReadGate
        secondListReadFinished = true
      }
      return route.fulfill({ status: 200, json: [initialItem] })
    }
    if (url.pathname === '/api/v1/lists') {
      workspaceListReads += 1
      return route.fulfill({
        status: 200,
        json: [
          {
            id: 'list-1',
            ownerId: 'owner-1',
            name: 'Liste synchronisée',
            description: '',
            domain: 'tasks',
            icon: '',
            color: '',
            visibility: 'private',
            commands: [],
            spaceId: 'space-1',
            version: 1,
          },
        ],
      })
    }
    if (url.pathname === '/api/v1/fields') {
      fieldReads += 1
      return route.fulfill({ status: 200, json: [] })
    }
    if (url.pathname === '/api/v1/spaces')
      return route.fulfill({
        status: 200,
        json: [
          {
            id: 'space-1',
            ownerId: 'owner-1',
            name: 'Espace synchronisé',
            description: '',
            icon: '',
            color: '',
            order: 1,
            version: 1,
          },
        ],
      })
    if (url.pathname === '/api/v1/folders' || url.pathname === '/api/v1/dashboards')
      return route.fulfill({ status: 200, json: [] })
    return route.fulfill({ status: 200, json: [] })
  })

  try {
    const initialListLoaded = page.waitForResponse((response) => {
      const url = new URL(response.url())
      return url.pathname === '/api/v1/items' && response.ok()
    })
    await page.goto('/listes?listId=list-1')
    await initialListLoaded
    await expect(page.getByText('Valeur initiale')).toBeVisible()
    await streamStarted

    secondTab = await context.newPage()
    await secondTab.goto('/listes?listId=list-1')
    await secondListReadStarted
    await expect(secondTab.getByText('Valeur initiale')).toBeVisible()
    expect(secondListReadFinished).toBe(false)
    await new Promise((resolve) => setTimeout(resolve, 400))
    await expect.poll(() => itemListReads).toBe(2)
    await expect(page.locator('[data-sync-state="online"]')).toBeVisible()
    const hierarchyReadsBeforeUpdates = { workspaceListReads, fieldReads }
    await page.locator('[data-dnd-id="item-1"]').click({ position: { x: 4, y: 4 } })
    const dialog = page.getByRole('dialog', { name: 'Détail de l’élément' })
    const title = dialog.getByLabel('Titre', { exact: true })
    const description = dialog.getByLabel('Description')
    await expect(title).toHaveValue('Valeur initiale')
    await expect(description).toContainText('Description déjà lue par REST')
    await description.fill('Description enregistrée localement')
    await expect.poll(() => itemWrites).toBe(1)
    await expect(dialog.getByText('Enregistré', { exact: true })).toBeVisible()
    await expect(description).toContainText('Description enregistrée localement')
    const itemListReadsBeforeUpdates = itemListReads
    await page.evaluate(() => {
      window.dispatchEvent(
        new CustomEvent('girdra:live-update', {
          detail: { resource: 'item', itemId: 'item-1', listId: 'list-1', version: 2 },
        }),
      )
    })
    expect(itemListReads).toBe(itemListReadsBeforeUpdates)
    expect({ workspaceListReads, fieldReads }).toEqual(hierarchyReadsBeforeUpdates)

    expect(streamRequests).toBe(1)
    expect(maxActiveStreams).toBe(1)

    releaseSecondListRead()
    releaseFirstStream()
    await expect(dialog.getByLabel('Titre', { exact: true })).toHaveValue(
      'Titre modifié en temps réel',
    )
    await expect(description).toContainText('Description enregistrée localement')
    await expect(secondTab.getByText('Titre modifié en temps réel')).toBeVisible()
    expect(maxActiveStreams).toBe(1)
    expect(itemListReads).toBe(itemListReadsBeforeUpdates)
    expect({ workspaceListReads, fieldReads }).toEqual(hierarchyReadsBeforeUpdates)

    await context.setOffline(true)
    await expect.poll(() => page.evaluate(() => navigator.onLine)).toBe(false)
    await expect(
      page.locator('[data-sync-state="offline"], [data-sync-state="degraded"]'),
    ).toBeVisible()
    await expect(dialog.getByLabel('Titre', { exact: true })).toHaveValue(
      'Titre modifié en temps réel',
    )
    currentItem = { ...currentItem, title: 'Titre repris après reconnexion', version: 4 }
    recoveryReady = true
    await context.setOffline(false)
    await expect(dialog.getByLabel('Titre', { exact: true })).toHaveValue(
      'Titre repris après reconnexion',
      { timeout: 15_000 },
    )
    await expect(secondTab.getByText('Titre repris après reconnexion')).toBeVisible({
      timeout: 15_000,
    })
  } finally {
    releaseSecondListRead()
    releaseFirstStream()
    await secondTab?.close()
  }
})
