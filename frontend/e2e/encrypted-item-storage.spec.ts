import { expect, test } from '@playwright/test'

test('persists only encrypted items and isolates cache by owner and workspace', async ({
  page,
}) => {
  await page.goto('/')

  const result = await page.evaluate(async () => {
    const modulePath = '/src/lib/sync/indexed-db-storage.ts'
    const { IndexedDbItemStorage } = await import(/* @vite-ignore */ modulePath)
    const rootKey = async (value: number) =>
      crypto.subtle.importKey('raw', new Uint8Array(32).fill(value), 'HKDF', false, ['deriveKey'])
    const storage = new IndexedDbItemStorage({ ownerId: 'owner-a', workspaceId: 'space-a' })
    const item = {
      id: 'item-a',
      listId: 'list-a',
      type: 'task',
      title: 'plaintext sentinel do-not-persist',
      description: 'private description',
      status: 'Open',
      order: 1,
      version: 3,
      attachments: [{ name: 'excluded attachment' }],
    }
    const key = await rootKey(1)
    await storage.save([item], key, 17)

    const databaseName = indexedDB.databases
      ? (await indexedDB.databases()).find((database) =>
          database.name?.startsWith('girdra-encrypted-item-cache'),
        )?.name
      : undefined
    if (!databaseName) throw new Error('Could not find encrypted cache database.')
    const database = await new Promise<IDBDatabase>((resolve, reject) => {
      const request = indexedDB.open(databaseName)
      request.onsuccess = () => resolve(request.result)
      request.onerror = () => reject(request.error)
    })
    const stored = await new Promise<unknown>((resolve, reject) => {
      const request = database.transaction('items').objectStore('items').get('item-a')
      request.onsuccess = () => resolve(request.result)
      request.onerror = () => reject(request.error)
    })
    const storedState = await new Promise<unknown>((resolve, reject) => {
      const request = database.transaction('syncState').objectStore('syncState').get('cursor')
      request.onsuccess = () => resolve(request.result)
      request.onerror = () => reject(request.error)
    })
    database.close()

    const loaded = await storage.load(key)
    const otherOwner = new IndexedDbItemStorage({ ownerId: 'owner-b', workspaceId: 'space-a' })
    const otherWorkspace = new IndexedDbItemStorage({ ownerId: 'owner-a', workspaceId: 'space-b' })
    await otherOwner.save([{ ...item, id: 'owner-item' }], key, 1)
    await otherWorkspace.save([{ ...item, id: 'workspace-item' }], key, 2)
    const isolation = [
      (await storage.load(key)).items,
      (await otherOwner.load(key)).items,
      (await otherWorkspace.load(key)).items,
    ]
    const wrongKeyResult = await storage.load(await rootKey(2)).then(
      () => 'resolved',
      (error: Error) => error.message,
    )
    const afterWrongKey = await storage.load(key)

    return {
      loadedItems: loaded.items,
      cursor: loaded.cursor,
      stored: JSON.stringify(stored),
      storedState: JSON.stringify(storedState),
      wrongKeyResult,
      afterWrongKey: afterWrongKey.items,
      cursorAfterWrongKey: afterWrongKey.cursor,
      isolation,
    }
  })

  expect(result.loadedItems).toEqual([
    {
      id: 'item-a',
      listId: 'list-a',
      type: 'task',
      title: 'plaintext sentinel do-not-persist',
      description: 'private description',
      status: 'Open',
      order: 1,
      version: 3,
    },
  ])
  expect(result.cursor).toBe(17)
  expect(result.stored).not.toContain('plaintext sentinel do-not-persist')
  expect(result.stored).not.toContain('private description')
  expect(result.stored).not.toContain('excluded attachment')
  expect(result.stored).toContain('ciphertext')
  expect(result.storedState).not.toContain('"cursor":17')
  expect(result.storedState).toContain('ciphertext')
  expect(result.wrongKeyResult).toContain('cache was cleared')
  expect(result.afterWrongKey).toEqual([])
  expect(result.cursorAfterWrongKey).toBe(0)
  expect(result.isolation.map((items) => items.map((item) => item.id))).toEqual([
    ['item-a'],
    ['owner-item'],
    ['workspace-item'],
  ])
})

test('decrypts a workspace-sized cache on a throttled client', async ({ page }) => {
  await page.goto('/')
  const cdp = await page.context().newCDPSession(page)
  await cdp.send('Emulation.setCPUThrottlingRate', { rate: 4 })

  try {
    const result = await page.evaluate(async () => {
      const modulePath = '/src/lib/sync/indexed-db-storage.ts'
      const { IndexedDbItemStorage } = await import(/* @vite-ignore */ modulePath)
      const rootKey = await crypto.subtle.importKey(
        'raw',
        new Uint8Array(32).fill(7),
        'HKDF',
        false,
        ['deriveKey'],
      )
      const storage = new IndexedDbItemStorage({
        ownerId: 'performance-owner',
        workspaceId: 'performance-space',
      })
      const items = Array.from({ length: 334 }, (_, index) => ({
        id: `item-${index}`,
        listId: 'list-1',
        type: 'task',
        title: `Item ${index}`,
        description: 'private description '.repeat(24),
        status: 'À faire',
        order: index,
        version: 1,
        fields: { private: { type: 'text', text: `field-${index}` } },
      }))

      await storage.save(items, rootKey, 2_048)
      const startedAt = performance.now()
      const cached = await storage.load(rootKey)
      const decryptMs = performance.now() - startedAt
      const databaseName = indexedDB.databases
        ? (await indexedDB.databases()).find((database) =>
            database.name?.startsWith('girdra-encrypted-item-cache-v2'),
          )?.name
        : undefined
      if (databaseName)
        await new Promise<void>((resolve) => {
          const request = indexedDB.deleteDatabase(databaseName)
          request.onsuccess = () => resolve()
          request.onerror = () => resolve()
          request.onblocked = () => resolve()
        })

      return { count: cached.items.length, cursor: cached.cursor, decryptMs }
    })

    console.log(
      `Encrypted cache: 334 items decrypted in ${result.decryptMs.toFixed(1)} ms at 4x CPU throttle`,
    )
    expect(result.count).toBe(334)
    expect(result.cursor).toBe(2_048)
    expect(result.decryptMs).toBeLessThan(10_000)
  } finally {
    await cdp.detach()
  }
})
