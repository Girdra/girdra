import { webcrypto } from 'node:crypto'
import { describe, expect, it, vi } from 'vitest'
import 'fake-indexeddb/auto'
import type { OrganizationItem, OrganizationList } from '@/lib/api'
import {
  bindOfflineOwner,
  cacheListItems,
  cacheLists,
  cachedListItems,
  clearOfflineData,
  completeQueuedCreate,
  completeQueuedUpdate,
  completeQueuedUpdateFromState,
  decryptOfflinePayload,
  discardConflictFromState,
  encryptOfflinePayload,
  enqueueCreate,
  enqueueUpdate,
  queuedOperations,
  type OfflineState,
} from './offlineStore'

let cacheKeyOwner = 'owner@example.test'
let cacheKeyFailure: Error | undefined

// The server derives a stable root key per account (`GET /v1/sync/cache-key`).
vi.mock('@/lib/api/client', () => ({
  request: vi.fn(async (path: string) => {
    if (path !== '/v1/sync/cache-key') throw new Error(`unexpected request ${path}`)
    if (cacheKeyFailure) throw cacheKeyFailure
    const digest = new Uint8Array(
      await webcrypto.subtle.digest('SHA-256', new TextEncoder().encode(cacheKeyOwner)),
    )
    const key = Buffer.from(digest).toString('base64url')
    return { key, keyId: `kid-${cacheKeyOwner}`, algorithm: 'HKDF-SHA-256/AES-GCM-256' }
  }),
}))

function shoppingList(ownerId: string): OrganizationList {
  return {
    id: 'shopping',
    ownerId,
    name: 'Groceries',
    description: '',
    domain: 'tasks',
    icon: '',
    color: '',
    visibility: 'private',
    commands: [],
    version: 1,
  }
}

function otherList(ownerId: string): OrganizationList {
  return { ...shoppingList(ownerId), id: 'other-list', name: 'Other space' }
}

describe('encrypted offline vault', () => {
  it('encrypts the financial data before it is stored and decrypts it in the browser', async () => {
    vi.stubGlobal('crypto', webcrypto)
    const state: OfflineState = {
      ownerId: 'owner@example.test',
      lists: [],
      items: {
        courses: [
          {
            id: 'item-1',
            listId: 'groceries',
            type: 'task',
            title: 'Purchase',
            description: 'Confidential',
            status: 'To do',
            order: 0,
            fields: {
              montant: { type: 'amount', amount: 123456 },
            },
            version: 2,
          },
        ],
      },
      recentListIds: ['groceries'],
      operations: [],
    }

    const encrypted = await encryptOfflinePayload(state)
    const storedBytes = new TextDecoder().decode(encrypted.ciphertext)

    expect(encrypted.key.extractable).toBe(false)
    expect(storedBytes).not.toContain('Confidential')
    expect(storedBytes).not.toContain('123456')
    await expect(decryptOfflinePayload(encrypted)).resolves.toEqual(state)
  })

  it('deletes the vault when the account changes in the same tab', async () => {
    await bindOfflineOwner(null)
    await bindOfflineOwner('Alice@Example.test')
    await (
      await import('./offlineStore')
    ).cacheLists([
      {
        id: 'shopping',
        ownerId: 'alice@example.test',
        name: 'Groceries',
        description: '',
        domain: 'tasks',
        icon: '',
        color: '',
        visibility: 'private',
        commands: [],
        version: 1,
      },
    ])
    expect(await readVaultRecord()).toBeDefined()

    await bindOfflineOwner('Bob@Example.test')

    expect(await readVaultRecord()).toBeUndefined()
    await bindOfflineOwner(null)
  })

  it('keeps the vault readable after a reload of the page (F5)', async () => {
    vi.stubGlobal('crypto', webcrypto)
    await bindOfflineOwner(null)
    await bindOfflineOwner('owner@example.test')
    await cacheLists([shoppingList('owner@example.test')])
    await enqueueCreate({
      id: 'offline-op',
      listId: 'shopping',
      type: 'task',
      title: 'Pain',
      description: '',
      status: '',
      order: 0,
      version: 0,
    })
    const before = await readVaultRecord()
    expect(before.keyId).toBeTruthy()
    expect(before).not.toHaveProperty('key')

    // A reload starts from a new JavaScript context: the memory of the module is lost.
    vi.resetModules()
    const reloaded = await import('./offlineStore')
    await reloaded.bindOfflineOwner('owner@example.test')

    await expect(reloaded.cachedLists()).resolves.toMatchObject([{ id: 'shopping' }])
    await expect(reloaded.offlineQueueSummary()).resolves.toMatchObject({ pending: 1 })
    await expect(reloaded.queuedOperations()).resolves.toMatchObject([{ id: 'offline-op' }])

    // A second tab of the same account shares the vault instead of locking it.
    vi.resetModules()
    const secondTab = await import('./offlineStore')
    await secondTab.bindOfflineOwner('owner@example.test')
    await secondTab.cacheLists([
      shoppingList('owner@example.test'),
      otherList('owner@example.test'),
    ])
    await expect(reloaded.cachedLists()).resolves.toHaveLength(2)
    await expect(reloaded.queuedOperations()).resolves.toMatchObject([{ id: 'offline-op' }])

    await reloaded.clearOfflineData()
    expect(await readVaultRecord()).toBeUndefined()
    await bindOfflineOwner(null)
  })

  it('locks the vault of another account without overwriting its ciphertext', async () => {
    vi.stubGlobal('crypto', webcrypto)
    await bindOfflineOwner(null)
    await bindOfflineOwner('owner@example.test')
    await cacheLists([shoppingList('owner@example.test')])
    const before = await readVaultRecord()

    vi.resetModules()
    cacheKeyOwner = 'other@example.test'
    const otherAccount = await import('./offlineStore')
    await otherAccount.bindOfflineOwner('other@example.test')
    await expect(otherAccount.cacheLists([])).rejects.toBeInstanceOf(
      otherAccount.OfflineVaultLockedError,
    )
    await expect(otherAccount.offlineQueueSummary()).rejects.toBeInstanceOf(
      otherAccount.OfflineVaultLockedError,
    )
    await otherAccount.clearOfflineData()
    const after = await readVaultRecord()
    expect(after.keyId).toBe(before.keyId)
    expect(new Uint8Array(after.ciphertext)).toEqual(new Uint8Array(before.ciphertext))

    await otherAccount.bindOfflineOwner('other@example.test')
    await otherAccount.recoverLockedOfflineVault()
    await otherAccount.cacheLists([otherList('other@example.test')])
    await expect(otherAccount.cachedLists()).resolves.toMatchObject([{ id: 'other-list' }])
    await otherAccount.clearOfflineData()
    cacheKeyOwner = 'owner@example.test'
    await bindOfflineOwner(null)
  })

  it('reports an unavailable key without touching the vault', async () => {
    vi.stubGlobal('crypto', webcrypto)
    await bindOfflineOwner(null)
    await bindOfflineOwner('owner@example.test')
    await cacheLists([shoppingList('owner@example.test')])
    const before = await readVaultRecord()

    vi.resetModules()
    cacheKeyFailure = new Error('offline')
    const offlineReload = await import('./offlineStore')
    await offlineReload.bindOfflineOwner('owner@example.test')
    await expect(offlineReload.cachedLists()).rejects.toBeInstanceOf(
      offlineReload.OfflineVaultKeyUnavailableError,
    )
    expect(new Uint8Array((await readVaultRecord()).ciphertext)).toEqual(
      new Uint8Array(before.ciphertext),
    )

    cacheKeyFailure = undefined
    await expect(offlineReload.cachedLists()).resolves.toMatchObject([{ id: 'shopping' }])
    await offlineReload.clearOfflineData()
    await bindOfflineOwner(null)
  })

  it('discards only the chosen conflict and keeps the later updates', () => {
    const base: OfflineState = {
      ownerId: 'owner@example.test',
      lists: [],
      recentListIds: ['shopping'],
      items: {
        shopping: [
          {
            id: 'item-1',
            listId: 'shopping',
            type: 'task',
            title: 'Pasta',
            description: 'kept note',
            status: 'To do',
            order: 0,
            version: 5,
          },
        ],
      },
      operations: [
        {
          id: 'conflict',
          kind: 'update',
          item: {
            id: 'item-1',
            listId: 'shopping',
            type: 'task',
            title: 'Pasta',
            description: '',
            status: 'To do',
            order: 0,
            version: 3,
          },
          changes: { description: 'conflicting change' },
          status: 'conflict',
        },
        {
          id: 'later',
          kind: 'update',
          item: {
            id: 'item-1',
            listId: 'shopping',
            type: 'task',
            title: 'Pasta',
            description: 'conflicting change',
            status: 'To do',
            order: 0,
            version: 4,
          },
          changes: { title: 'Wholewheat pasta' },
          status: 'pending',
        },
      ],
    }

    discardConflictFromState(base, 'conflict')

    expect(base.operations).toMatchObject([{ id: 'later', rebase: true }])
    expect(base.items.shopping?.[0]).toMatchObject({
      title: 'Pasta',
      description: 'kept note',
    })
  })

  it('invalidates the outdated list cache after a discard without a later change', () => {
    const state: OfflineState = {
      ownerId: 'owner@example.test',
      lists: [],
      recentListIds: ['shopping'],
      items: {
        shopping: [
          {
            id: 'item-1',
            listId: 'shopping',
            type: 'task',
            title: 'Old local value',
            description: '',
            status: 'To do',
            order: 0,
            version: 2,
          },
        ],
      },
      operations: [
        {
          id: 'conflict',
          kind: 'update',
          item: {
            id: 'item-1',
            listId: 'shopping',
            type: 'task',
            title: 'Old local value',
            description: '',
            status: 'To do',
            order: 0,
            version: 2,
          },
          changes: { title: 'conflicting local value' },
          status: 'conflict',
        },
      ],
    }

    discardConflictFromState(state, 'conflict')

    expect(state.recentListIds).not.toContain('shopping')
    expect(state.items.shopping).toBeUndefined()
  })

  it('rebases the remaining local updates on the server answer', () => {
    const base: OfflineState = {
      ownerId: 'owner@example.test',
      lists: [],
      recentListIds: ['shopping'],
      items: {
        shopping: [
          {
            id: 'item-1',
            listId: 'shopping',
            type: 'task',
            title: 'Optimistic title',
            description: 'old local value',
            status: 'To do',
            order: 0,
            fields: {
              edited: { type: 'text', text: 'new local value' },
              unchanged: { type: 'text', text: 'old base' },
            },
            version: 4,
          },
        ],
      },
      operations: [
        {
          id: 'saved-op',
          kind: 'update',
          item: {
            id: 'item-1',
            listId: 'shopping',
            type: 'task',
            title: 'Initial title',
            description: '',
            status: 'To do',
            order: 0,
            version: 3,
          },
          changes: { description: 'old local value' },
          status: 'pending',
        },
        {
          id: 'later-op',
          kind: 'update',
          item: {
            id: 'item-1',
            listId: 'shopping',
            type: 'task',
            title: 'Initial title',
            description: 'old local value',
            status: 'To do',
            order: 0,
            fields: {
              edited: { type: 'text', text: 'old local value' },
              unchanged: { type: 'text', text: 'old base' },
            },
            version: 4,
          },
          changes: {
            title: 'Optimistic title',
            fields: {
              edited: { type: 'text', text: 'new local value' },
              unchanged: { type: 'text', text: 'old base' },
            },
          },
          status: 'pending',
        },
      ],
    }
    const saved: OrganizationItem = {
      id: 'item-1',
      listId: 'shopping',
      type: 'task',
      title: 'Initial title',
      description: 'remote value',
      status: 'To do',
      order: 0,
      fields: {
        edited: { type: 'text', text: 'old local value' },
        unchanged: { type: 'text', text: 'remote value' },
        remoteOnly: { type: 'text', text: 'champ distant' },
      },
      version: 8,
    }

    completeQueuedUpdateFromState(base, 'saved-op', saved)

    expect(base.operations).toMatchObject([{ id: 'later-op', rebase: true }])
    expect(base.items.shopping?.[0]).toMatchObject({
      title: 'Optimistic title',
      description: 'remote value',
      version: 9,
      fields: {
        edited: { type: 'text', text: 'new local value' },
        unchanged: { type: 'text', text: 'remote value' },
        remoteOnly: { type: 'text', text: 'champ distant' },
      },
    })
  })

  it('rebases a server edit after the success of an operation with a temporary id', () => {
    const saved: OrganizationItem = {
      id: 'server-item',
      listId: 'shopping',
      type: 'task',
      title: 'Wholewheat bread',
      description: '',
      status: 'To do',
      order: 0,
      version: 2,
    }
    const state: OfflineState = {
      ownerId: 'owner@example.test',
      lists: [],
      items: { shopping: [saved] },
      recentListIds: [],
      operations: [
        {
          id: 'later-server-update',
          kind: 'update',
          item: { ...saved, version: 3 },
          changes: { description: 'With wholewheat bread' },
          status: 'pending',
        },
      ],
    }

    completeQueuedUpdateFromState(state, 'earlier-temp-update', saved, 'temporary-create-id')

    expect(state.operations).toMatchObject([{ id: 'later-server-update', rebase: true }])
    expect(state.items.shopping?.[0]).toMatchObject({
      id: 'server-item',
      title: 'Wholewheat bread',
      description: 'With wholewheat bread',
      offlinePending: true,
    })
  })

  it('projects a pending edit again after a GET before the next offline read', async () => {
    vi.stubGlobal('crypto', webcrypto)
    await bindOfflineOwner(null)
    await bindOfflineOwner('owner@example.test')
    const original: OrganizationItem = {
      id: 'item-1',
      listId: 'shopping',
      type: 'task',
      title: 'Milk',
      description: 'base',
      status: 'To do',
      order: 0,
      version: 1,
    }
    await cacheListItems('shopping', [original])
    await enqueueUpdate(original, { title: 'Semi-skimmed milk' })

    const onlineProjection = await cacheListItems('shopping', [
      { ...original, title: 'Milk', description: 'server change', version: 2 },
    ])

    expect(onlineProjection).toMatchObject([
      {
        title: 'Semi-skimmed milk',
        description: 'server change',
        offlinePending: true,
      },
    ])
    await expect(cachedListItems('shopping')).resolves.toMatchObject([
      {
        id: 'item-1',
        title: 'Semi-skimmed milk',
        description: 'server change',
        version: 3,
        offlinePending: true,
      },
    ])
    await clearOfflineData()
  })

  it('keeps the uncertain marker of an initial PUT whose answer was lost', async () => {
    vi.stubGlobal('crypto', webcrypto)
    await bindOfflineOwner(null)
    await bindOfflineOwner('owner@example.test')
    const original: OrganizationItem = {
      id: 'item-1',
      listId: 'shopping',
      type: 'task',
      title: 'Milk',
      description: '',
      status: 'To do',
      order: 0,
      version: 1,
    }

    await enqueueUpdate(original, { title: 'Organic milk' }, true)

    await expect(queuedOperations()).resolves.toMatchObject([
      { kind: 'update', changes: { title: 'Organic milk' }, uncertain: true },
    ])
    await clearOfflineData()
  })

  it('resolves a temporary edit atomically after the concurrent end of the creation', async () => {
    vi.stubGlobal('crypto', webcrypto)
    await bindOfflineOwner(null)
    await bindOfflineOwner('owner@example.test')
    const temporaryItem: OrganizationItem = {
      id: 'offline-create-race',
      listId: 'shopping',
      type: 'task',
      title: 'Pain',
      description: '',
      status: '',
      order: 0,
      version: 0,
    }
    await cacheListItems('shopping', [])
    await enqueueCreate(temporaryItem)
    await enqueueUpdate({ ...temporaryItem, offlinePending: true }, { title: 'Wholewheat bread' })
    const operationsBeforeCreate = await queuedOperations()
    const createOperation = operationsBeforeCreate.find((operation) => operation.kind === 'create')
    const firstUpdate = operationsBeforeCreate.find((operation) => operation.kind === 'update')
    if (createOperation?.kind !== 'create' || firstUpdate?.kind !== 'update')
      throw new Error('The creation and its first edit must stay queued.')
    const created: OrganizationItem = {
      ...temporaryItem,
      id: 'server-item',
      status: 'To do',
      version: 1,
    }
    await completeQueuedCreate(createOperation.id, temporaryItem.id, created)

    const [updated, updatedAgain] = await Promise.all([
      enqueueUpdate(
        { ...temporaryItem, offlinePending: true },
        { description: 'With wholewheat bread' },
      ),
      enqueueUpdate({ ...temporaryItem, offlinePending: true }, { order: 2 }),
    ])

    await expect(queuedOperations()).resolves.toMatchObject([
      {
        kind: 'update',
        id: firstUpdate.id,
        item: { id: temporaryItem.id },
        serverId: 'server-item',
        changes: { title: 'Wholewheat bread' },
        rebase: true,
      },
      {
        kind: 'update',
        item: { id: 'server-item', title: 'Wholewheat bread' },
        changes: { description: 'With wholewheat bread' },
        rebase: true,
      },
      {
        kind: 'update',
        item: {
          id: 'server-item',
          title: 'Wholewheat bread',
          description: 'With wholewheat bread',
        },
        changes: { order: 2 },
        rebase: true,
      },
    ])

    await completeQueuedUpdate(
      firstUpdate.id,
      { ...created, title: 'Wholewheat bread', version: 2 },
      temporaryItem.id,
    )
    await expect(queuedOperations()).resolves.toMatchObject([
      { kind: 'update', item: { id: 'server-item' }, rebase: true },
      { kind: 'update', item: { id: 'server-item' }, rebase: true },
    ])
    await expect(cachedListItems('shopping')).resolves.toMatchObject([
      {
        id: 'server-item',
        title: 'Wholewheat bread',
        description: 'With wholewheat bread',
        order: 2,
        offlinePending: true,
      },
    ])
    expect(updated).toMatchObject({
      id: 'server-item',
      title: 'Wholewheat bread',
      description: 'With wholewheat bread',
      offlinePending: true,
    })
    expect(updatedAgain).toMatchObject({
      id: 'server-item',
      title: 'Wholewheat bread',
      description: 'With wholewheat bread',
      order: 2,
      offlinePending: true,
    })
    await clearOfflineData()
  })
})

async function readVaultRecord() {
  const database = await new Promise<IDBDatabase>((resolve, reject) => {
    const request = indexedDB.open('girdra-offline-v1', 1)
    request.onupgradeneeded = () => request.result.createObjectStore('vault', { keyPath: 'id' })
    request.onsuccess = () => resolve(request.result)
    request.onerror = () => reject(request.error)
  })
  try {
    return await new Promise<{ keyId: string; ciphertext: ArrayBuffer; key?: CryptoKey }>(
      (resolve, reject) => {
        const request = database.transaction('vault', 'readonly').objectStore('vault').get('state')
        request.onsuccess = () => resolve(request.result)
        request.onerror = () => reject(request.error)
      },
    )
  } finally {
    database.close()
  }
}
