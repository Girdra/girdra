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

// Le serveur dérive une clé racine stable par compte (`GET /v1/sync/cache-key`).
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
    name: 'Courses',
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
  return { ...shoppingList(ownerId), id: 'other-list', name: 'Autre espace' }
}

describe('coffre hors ligne chiffré', () => {
  it('chiffre les données financières avant persistance et les déchiffre côté navigateur', async () => {
    vi.stubGlobal('crypto', webcrypto)
    const state: OfflineState = {
      ownerId: 'owner@example.test',
      lists: [],
      items: {
        courses: [
          {
            id: 'item-1',
            listId: 'courses',
            type: 'task',
            title: 'Achat',
            description: 'Confidentiel',
            status: 'À faire',
            order: 0,
            fields: {
              montant: { type: 'amount', amount: 123456 },
            },
            version: 2,
          },
        ],
      },
      recentListIds: ['courses'],
      operations: [],
    }

    const encrypted = await encryptOfflinePayload(state)
    const storedBytes = new TextDecoder().decode(encrypted.ciphertext)

    expect(encrypted.key.extractable).toBe(false)
    expect(storedBytes).not.toContain('Confidentiel')
    expect(storedBytes).not.toContain('123456')
    await expect(decryptOfflinePayload(encrypted)).resolves.toEqual(state)
  })

  it('supprime le vault quand le compte change dans le même onglet', async () => {
    await bindOfflineOwner(null)
    await bindOfflineOwner('Alice@Example.test')
    await (
      await import('./offlineStore')
    ).cacheLists([
      {
        id: 'shopping',
        ownerId: 'alice@example.test',
        name: 'Courses',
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

  it('conserve le coffre lisible après un rechargement de la page (F5)', async () => {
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

    // Un rechargement repart d’un contexte JavaScript neuf : la mémoire du module est perdue.
    vi.resetModules()
    const reloaded = await import('./offlineStore')
    await reloaded.bindOfflineOwner('owner@example.test')

    await expect(reloaded.cachedLists()).resolves.toMatchObject([{ id: 'shopping' }])
    await expect(reloaded.offlineQueueSummary()).resolves.toMatchObject({ pending: 1 })
    await expect(reloaded.queuedOperations()).resolves.toMatchObject([{ id: 'offline-op' }])

    // Un second onglet du même compte partage le coffre au lieu de le verrouiller.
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

  it('verrouille le coffre d’un autre compte sans écraser son ciphertext', async () => {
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

  it('signale une clé indisponible sans toucher au coffre', async () => {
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

  it('abandonne uniquement le conflit choisi et conserve les mises à jour ultérieures', () => {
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
            title: 'Pâtes',
            description: 'note conservée',
            status: 'À faire',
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
            title: 'Pâtes',
            description: '',
            status: 'À faire',
            order: 0,
            version: 3,
          },
          changes: { description: 'modification en conflit' },
          status: 'conflict',
        },
        {
          id: 'later',
          kind: 'update',
          item: {
            id: 'item-1',
            listId: 'shopping',
            type: 'task',
            title: 'Pâtes',
            description: 'modification en conflit',
            status: 'À faire',
            order: 0,
            version: 4,
          },
          changes: { title: 'Pâtes complètes' },
          status: 'pending',
        },
      ],
    }

    discardConflictFromState(base, 'conflict')

    expect(base.operations).toMatchObject([{ id: 'later', rebase: true }])
    expect(base.items.shopping?.[0]).toMatchObject({
      title: 'Pâtes',
      description: 'note conservée',
    })
  })

  it('invalide le cache de liste périmé après abandon sans modification ultérieure', () => {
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
            title: 'Ancienne valeur locale',
            description: '',
            status: 'À faire',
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
            title: 'Ancienne valeur locale',
            description: '',
            status: 'À faire',
            order: 0,
            version: 2,
          },
          changes: { title: 'valeur locale en conflit' },
          status: 'conflict',
        },
      ],
    }

    discardConflictFromState(state, 'conflict')

    expect(state.recentListIds).not.toContain('shopping')
    expect(state.items.shopping).toBeUndefined()
  })

  it('rebases les mises à jour locales restantes sur la réponse serveur', () => {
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
            title: 'Titre optimiste',
            description: 'ancienne valeur locale',
            status: 'À faire',
            order: 0,
            fields: {
              edited: { type: 'text', text: 'nouvelle valeur locale' },
              unchanged: { type: 'text', text: 'ancienne base' },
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
            title: 'Titre initial',
            description: '',
            status: 'À faire',
            order: 0,
            version: 3,
          },
          changes: { description: 'ancienne valeur locale' },
          status: 'pending',
        },
        {
          id: 'later-op',
          kind: 'update',
          item: {
            id: 'item-1',
            listId: 'shopping',
            type: 'task',
            title: 'Titre initial',
            description: 'ancienne valeur locale',
            status: 'À faire',
            order: 0,
            fields: {
              edited: { type: 'text', text: 'ancienne valeur locale' },
              unchanged: { type: 'text', text: 'ancienne base' },
            },
            version: 4,
          },
          changes: {
            title: 'Titre optimiste',
            fields: {
              edited: { type: 'text', text: 'nouvelle valeur locale' },
              unchanged: { type: 'text', text: 'ancienne base' },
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
      title: 'Titre initial',
      description: 'valeur distante',
      status: 'À faire',
      order: 0,
      fields: {
        edited: { type: 'text', text: 'ancienne valeur locale' },
        unchanged: { type: 'text', text: 'valeur distante' },
        remoteOnly: { type: 'text', text: 'champ distant' },
      },
      version: 8,
    }

    completeQueuedUpdateFromState(base, 'saved-op', saved)

    expect(base.operations).toMatchObject([{ id: 'later-op', rebase: true }])
    expect(base.items.shopping?.[0]).toMatchObject({
      title: 'Titre optimiste',
      description: 'valeur distante',
      version: 9,
      fields: {
        edited: { type: 'text', text: 'nouvelle valeur locale' },
        unchanged: { type: 'text', text: 'valeur distante' },
        remoteOnly: { type: 'text', text: 'champ distant' },
      },
    })
  })

  it('rebase une édition serveur après la réussite d’une opération en ID temporaire', () => {
    const saved: OrganizationItem = {
      id: 'server-item',
      listId: 'shopping',
      type: 'task',
      title: 'Pain complet',
      description: '',
      status: 'À faire',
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
          changes: { description: 'Avec mie complète' },
          status: 'pending',
        },
      ],
    }

    completeQueuedUpdateFromState(state, 'earlier-temp-update', saved, 'temporary-create-id')

    expect(state.operations).toMatchObject([{ id: 'later-server-update', rebase: true }])
    expect(state.items.shopping?.[0]).toMatchObject({
      id: 'server-item',
      title: 'Pain complet',
      description: 'Avec mie complète',
      offlinePending: true,
    })
  })

  it('reprojette une édition en attente après un GET avant la lecture hors ligne suivante', async () => {
    vi.stubGlobal('crypto', webcrypto)
    await bindOfflineOwner(null)
    await bindOfflineOwner('owner@example.test')
    const original: OrganizationItem = {
      id: 'item-1',
      listId: 'shopping',
      type: 'task',
      title: 'Lait',
      description: 'base',
      status: 'À faire',
      order: 0,
      version: 1,
    }
    await cacheListItems('shopping', [original])
    await enqueueUpdate(original, { title: 'Lait demi-écrémé' })

    const onlineProjection = await cacheListItems('shopping', [
      { ...original, title: 'Lait', description: 'modification serveur', version: 2 },
    ])

    expect(onlineProjection).toMatchObject([
      {
        title: 'Lait demi-écrémé',
        description: 'modification serveur',
        offlinePending: true,
      },
    ])
    await expect(cachedListItems('shopping')).resolves.toMatchObject([
      {
        id: 'item-1',
        title: 'Lait demi-écrémé',
        description: 'modification serveur',
        version: 3,
        offlinePending: true,
      },
    ])
    await clearOfflineData()
  })

  it('conserve le marqueur incertain d’un PUT initial dont la réponse a été perdue', async () => {
    vi.stubGlobal('crypto', webcrypto)
    await bindOfflineOwner(null)
    await bindOfflineOwner('owner@example.test')
    const original: OrganizationItem = {
      id: 'item-1',
      listId: 'shopping',
      type: 'task',
      title: 'Lait',
      description: '',
      status: 'À faire',
      order: 0,
      version: 1,
    }

    await enqueueUpdate(original, { title: 'Lait bio' }, true)

    await expect(queuedOperations()).resolves.toMatchObject([
      { kind: 'update', changes: { title: 'Lait bio' }, uncertain: true },
    ])
    await clearOfflineData()
  })

  it('résout atomiquement une édition temporaire après la fin concurrente de la création', async () => {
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
    await enqueueUpdate({ ...temporaryItem, offlinePending: true }, { title: 'Pain complet' })
    const operationsBeforeCreate = await queuedOperations()
    const createOperation = operationsBeforeCreate.find((operation) => operation.kind === 'create')
    const firstUpdate = operationsBeforeCreate.find((operation) => operation.kind === 'update')
    if (createOperation?.kind !== 'create' || firstUpdate?.kind !== 'update')
      throw new Error('La création et sa première édition doivent rester en file.')
    const created: OrganizationItem = {
      ...temporaryItem,
      id: 'server-item',
      status: 'À faire',
      version: 1,
    }
    await completeQueuedCreate(createOperation.id, temporaryItem.id, created)

    const [updated, updatedAgain] = await Promise.all([
      enqueueUpdate(
        { ...temporaryItem, offlinePending: true },
        { description: 'Avec mie complète' },
      ),
      enqueueUpdate({ ...temporaryItem, offlinePending: true }, { order: 2 }),
    ])

    await expect(queuedOperations()).resolves.toMatchObject([
      {
        kind: 'update',
        id: firstUpdate.id,
        item: { id: temporaryItem.id },
        serverId: 'server-item',
        changes: { title: 'Pain complet' },
        rebase: true,
      },
      {
        kind: 'update',
        item: { id: 'server-item', title: 'Pain complet' },
        changes: { description: 'Avec mie complète' },
        rebase: true,
      },
      {
        kind: 'update',
        item: { id: 'server-item', title: 'Pain complet', description: 'Avec mie complète' },
        changes: { order: 2 },
        rebase: true,
      },
    ])

    await completeQueuedUpdate(
      firstUpdate.id,
      { ...created, title: 'Pain complet', version: 2 },
      temporaryItem.id,
    )
    await expect(queuedOperations()).resolves.toMatchObject([
      { kind: 'update', item: { id: 'server-item' }, rebase: true },
      { kind: 'update', item: { id: 'server-item' }, rebase: true },
    ])
    await expect(cachedListItems('shopping')).resolves.toMatchObject([
      {
        id: 'server-item',
        title: 'Pain complet',
        description: 'Avec mie complète',
        order: 2,
        offlinePending: true,
      },
    ])
    expect(updated).toMatchObject({
      id: 'server-item',
      title: 'Pain complet',
      description: 'Avec mie complète',
      offlinePending: true,
    })
    expect(updatedAgain).toMatchObject({
      id: 'server-item',
      title: 'Pain complet',
      description: 'Avec mie complète',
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
