import { beforeEach, describe, expect, it, vi } from 'vitest'

const offline = vi.hoisted(() => ({
  cacheLists: vi.fn(),
  cacheListItems: vi.fn(),
  cachedLists: vi.fn(),
  cachedListItems: vi.fn(),
  completeQueuedCreate: vi.fn(),
  completeQueuedUpdate: vi.fn(),
  discardConflict: vi.fn(),
  currentOfflineOwner: vi.fn(() => 'owner@example.test'),
  enqueueCreate: vi.fn(async (item: unknown) => item),
  enqueueUpdate: vi.fn(
    async (
      item: { version: number; [key: string]: unknown },
      changes: Record<string, unknown>,
      uncertain?: boolean,
    ) => ({
      ...item,
      ...changes,
      version: item.version + 1,
      ...(uncertain ? { uncertain: true } : {}),
    }),
  ),
  hasPendingOrCompletedCreate: vi.fn(),
  markOperationConflict: vi.fn(),
  markOperationUncertain: vi.fn(),
  offlineQueueSummary: vi.fn(),
  queuedOperations: vi.fn(),
  removeOperation: vi.fn(),
  replaceCachedItem: vi.fn(),
}))

vi.mock('@/pwa/offlineStore', () => offline)

import { ApiError } from '@/lib/api/client'
import {
  api,
  createOrganizationItem,
  listOrganizationItems,
  listOrganizationLists,
  saveOrganizationItem,
  syncOfflineOperations,
  type OrganizationItem,
  type OrganizationList,
} from './api'

const list: OrganizationList = {
  id: 'shopping',
  ownerId: 'owner',
  name: 'Courses',
  description: '',
  domain: 'tasks',
  icon: '',
  color: '',
  visibility: 'private',
  commands: [],
  version: 1,
}

const item: OrganizationItem = {
  id: 'item-1',
  listId: list.id,
  type: 'task',
  title: 'Lait',
  description: '',
  status: 'À faire',
  order: 0,
  version: 3,
}

const response = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })

describe('API hors ligne', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', vi.fn())
    offline.cacheLists.mockReset()
    offline.cacheListItems.mockReset()
    offline.cachedLists.mockReset().mockResolvedValue([list])
    offline.cachedListItems.mockReset().mockResolvedValue([item])
    offline.completeQueuedCreate.mockReset()
    offline.completeQueuedUpdate.mockReset()
    offline.enqueueCreate.mockReset().mockImplementation(async (value) => value)
    offline.enqueueUpdate.mockReset().mockImplementation(async (value, changes, uncertain) => ({
      ...value,
      ...changes,
      version: value.version + 1,
      ...(uncertain ? { uncertain: true } : {}),
    }))
    offline.queuedOperations.mockReset().mockResolvedValue([])
    offline.hasPendingOrCompletedCreate.mockReset().mockResolvedValue(false)
    offline.currentOfflineOwner.mockReset().mockReturnValue('owner@example.test')
    offline.markOperationConflict.mockReset()
    offline.markOperationUncertain.mockReset()
    offline.removeOperation.mockReset()
  })

  it('sert les listes récemment mises en cache si le réseau est indisponible', async () => {
    vi.mocked(fetch).mockRejectedValueOnce(new Error('offline'))

    await expect(listOrganizationLists()).resolves.toEqual([list])
  })

  it('sert les items mis en cache pour consultation hors ligne', async () => {
    vi.mocked(fetch).mockRejectedValueOnce(new Error('offline'))

    await expect(listOrganizationItems(list.id)).resolves.toEqual([item])
  })

  it('route la méthode publique des items vers le cache hors ligne', async () => {
    vi.mocked(fetch).mockRejectedValueOnce(new Error('offline'))

    await expect(api.listOrganizationItems(list.id)).resolves.toEqual([item])
  })

  it('retourne aussi la projection locale pending après un GET REST réussi', async () => {
    const serverItems = [item]
    const projectedItems = [{ ...item, title: 'Lait bio', offlinePending: true }]
    offline.cacheListItems.mockResolvedValueOnce(projectedItems)
    vi.mocked(fetch).mockResolvedValueOnce(response(serverItems))

    await expect(listOrganizationItems(list.id)).resolves.toEqual(projectedItems)
    expect(offline.cacheListItems).toHaveBeenCalledWith(list.id, serverItems)
  })

  it('met en file une création hors ligne avec un ID temporaire stable', async () => {
    vi.mocked(fetch).mockRejectedValueOnce(new Error('offline'))

    const created = await createOrganizationItem(list.id, 'task', 'Pain')
    const requestBody = JSON.parse(String(vi.mocked(fetch).mock.calls[0]?.[1]?.body))

    expect(created).toMatchObject({ listId: list.id, title: 'Pain', version: 0 })
    expect(requestBody.idempotencyKey).toBe(created.id)
    expect(offline.enqueueCreate).toHaveBeenCalledWith(created)
  })

  it('met en file une mise à jour hors ligne avec une version optimiste', async () => {
    vi.mocked(fetch).mockRejectedValueOnce(new Error('offline'))

    const updated = await saveOrganizationItem(item, { title: 'Lait demi-écrémé' })

    expect(updated).toMatchObject({ id: item.id, title: 'Lait demi-écrémé', version: 4 })
    expect(offline.enqueueUpdate).toHaveBeenCalledWith(item, { title: 'Lait demi-écrémé' }, true)
  })

  it('reconcilie un PUT initial dont la réponse réseau a été perdue', async () => {
    const changes = { title: 'Lait bio' }
    const pending = {
      id: 'op-lost-interactive-put',
      kind: 'update' as const,
      item,
      changes,
      status: 'pending' as const,
      uncertain: true,
    }
    const saved = { ...item, ...changes, version: item.version + 1 }
    offline.queuedOperations.mockResolvedValueOnce([pending])
    vi.mocked(fetch)
      .mockRejectedValueOnce(new ApiError('network response lost', 0))
      .mockResolvedValueOnce(response(saved))

    await saveOrganizationItem(item, changes)
    await syncOfflineOperations()

    expect(offline.enqueueUpdate).toHaveBeenCalledWith(item, changes, true)
    expect(fetch).toHaveBeenCalledTimes(2)
    expect(fetch).toHaveBeenNthCalledWith(2, `/api/v1/items/${item.id}`, expect.anything())
    expect(offline.completeQueuedUpdate).toHaveBeenCalledWith(pending.id, saved, item.id)
  })

  it('met en file une édition de création temporaire même si le réseau revient avant le rejeu', async () => {
    const temporaryId = 'offline-create-pending'
    const temporaryItem = { ...item, id: temporaryId, version: 0, offlinePending: true }
    offline.hasPendingOrCompletedCreate.mockResolvedValueOnce(true)

    await saveOrganizationItem(temporaryItem, { title: 'Pain complet' })

    expect(fetch).not.toHaveBeenCalled()
    expect(offline.enqueueUpdate).toHaveBeenCalledWith(temporaryItem, { title: 'Pain complet' })
  })

  it('conserve et signale une mutation dont la version est en conflit au rejeu', async () => {
    offline.queuedOperations.mockResolvedValueOnce([
      { id: 'op-1', kind: 'update', item, changes: { title: 'Lait bio' }, status: 'pending' },
    ])
    vi.mocked(fetch).mockResolvedValueOnce(response({ detail: 'conflict' }, 409))

    await syncOfflineOperations()

    expect(offline.markOperationConflict).toHaveBeenCalledWith('op-1')
    expect(offline.removeOperation).not.toHaveBeenCalled()
  })

  it('rejoue les créations avec leur même clé d’idempotence', async () => {
    const pending = {
      id: 'offline-key',
      kind: 'create' as const,
      listId: list.id,
      item: { ...item, id: 'offline-key', version: 0, title: 'Pain' },
      status: 'pending' as const,
    }
    const created = { ...item, id: 'server-item', title: 'Pain', version: 1 }
    offline.queuedOperations.mockResolvedValueOnce([pending])
    vi.mocked(fetch).mockResolvedValueOnce(response(created))

    await syncOfflineOperations()

    expect(fetch).toHaveBeenCalledOnce()
    const requestBody = JSON.parse(String(vi.mocked(fetch).mock.calls[0]?.[1]?.body))
    expect(requestBody.idempotencyKey).toBe(pending.id)
    expect(offline.completeQueuedCreate).toHaveBeenCalledWith(pending.id, pending.id, created)
  })

  it('garde l’intention de création immuable et rejoue son édition sur l’ID serveur', async () => {
    const temporaryId = 'offline-create-key'
    const createItem = { ...item, id: temporaryId, title: 'Pain', status: '', version: 0 }
    const pendingCreate = {
      id: temporaryId,
      kind: 'create' as const,
      listId: list.id,
      item: createItem,
      status: 'pending' as const,
    }
    const pendingUpdate = {
      id: 'op-after-create',
      kind: 'update' as const,
      item: createItem,
      changes: { title: 'Pain complet' },
      status: 'pending' as const,
    }
    const created = { ...item, id: 'server-item', title: 'Pain', version: 1 }
    const saved = { ...created, title: 'Pain complet', version: 2 }
    offline.queuedOperations.mockResolvedValueOnce([pendingCreate, pendingUpdate])
    vi.mocked(fetch)
      .mockResolvedValueOnce(response(created, 201))
      .mockResolvedValueOnce(response(saved))

    await syncOfflineOperations()

    const createBody = JSON.parse(String(vi.mocked(fetch).mock.calls[0]?.[1]?.body))
    const updateBody = JSON.parse(String(vi.mocked(fetch).mock.calls[1]?.[1]?.body))
    expect(createBody).toMatchObject({ idempotencyKey: temporaryId, title: 'Pain' })
    expect(vi.mocked(fetch).mock.calls[1]?.[0]).toBe('/api/v1/items/server-item')
    expect(updateBody).toMatchObject({ title: 'Pain complet', version: 1 })
    expect(offline.completeQueuedCreate).toHaveBeenCalledWith(temporaryId, temporaryId, created)
    expect(offline.completeQueuedUpdate).toHaveBeenCalledWith(pendingUpdate.id, saved, temporaryId)
  })

  it('rejoue une création à réponse perdue avant son édition locale sans collision', async () => {
    const temporaryId = 'offline-create-key'
    const createItem = { ...item, id: temporaryId, title: 'Pain', status: '', version: 0 }
    const pendingCreate = {
      id: temporaryId,
      kind: 'create' as const,
      listId: list.id,
      item: createItem,
      status: 'pending' as const,
    }
    const pendingUpdate = {
      id: 'op-after-lost-create',
      kind: 'update' as const,
      item: createItem,
      changes: { title: 'Pain complet' },
      status: 'pending' as const,
    }
    const created = { ...item, id: 'server-item', title: 'Pain', version: 1 }
    const saved = { ...created, title: 'Pain complet', version: 2 }
    offline.queuedOperations
      .mockResolvedValueOnce([pendingCreate])
      .mockResolvedValueOnce([pendingCreate, pendingUpdate])
    vi.mocked(fetch).mockImplementationOnce(async () => {
      // Le serveur a créé l’item, mais la réponse s’est perdue pendant le transport.
      throw new Error('response lost after create')
    })

    await syncOfflineOperations()
    expect(offline.removeOperation).not.toHaveBeenCalled()

    vi.mocked(fetch)
      .mockReset()
      .mockResolvedValueOnce(response(created))
      .mockResolvedValueOnce(response(saved))
    await syncOfflineOperations()

    const retryCreateBody = JSON.parse(String(vi.mocked(fetch).mock.calls[0]?.[1]?.body))
    const updateBody = JSON.parse(String(vi.mocked(fetch).mock.calls[1]?.[1]?.body))
    expect(retryCreateBody).toMatchObject({ idempotencyKey: temporaryId, title: 'Pain' })
    expect(vi.mocked(fetch).mock.calls[1]?.[0]).toBe('/api/v1/items/server-item')
    expect(updateBody).toMatchObject({ title: 'Pain complet', version: 1 })
    expect(offline.completeQueuedCreate).toHaveBeenCalledWith(temporaryId, temporaryId, created)
    expect(offline.completeQueuedUpdate).toHaveBeenCalledWith(pendingUpdate.id, saved, temporaryId)
  })

  it('rejoue les mises à jour avec leur version optimiste mise en file', async () => {
    offline.queuedOperations.mockResolvedValueOnce([
      { id: 'op-update', kind: 'update', item, changes: { title: 'Lait bio' }, status: 'pending' },
    ])
    vi.mocked(fetch).mockResolvedValueOnce(response({ ...item, title: 'Lait bio', version: 4 }))

    await syncOfflineOperations()

    expect(fetch).toHaveBeenCalledOnce()
    const requestBody = JSON.parse(String(vi.mocked(fetch).mock.calls[0]?.[1]?.body))
    expect(requestBody).toMatchObject({ title: 'Lait bio', version: 3 })
    expect(offline.completeQueuedUpdate).toHaveBeenCalledWith(
      'op-update',
      expect.objectContaining({ id: item.id, version: 4 }),
      item.id,
    )
  })

  it('termine un PUT incertain si une lecture confirme sa réponse perdue', async () => {
    const pending = {
      id: 'op-lost-response',
      kind: 'update' as const,
      item,
      changes: { title: 'Lait bio' },
      status: 'pending' as const,
    }
    const uncertain = { ...pending, uncertain: true }
    let serverItem = item
    offline.queuedOperations.mockResolvedValueOnce([pending]).mockResolvedValueOnce([uncertain])
    vi.mocked(fetch).mockImplementationOnce(async (_input, init) => {
      if (init?.method === 'PUT') serverItem = { ...item, title: 'Lait bio', version: 4 }
      throw new Error('response lost after commit')
    })

    await syncOfflineOperations()
    expect(offline.markOperationUncertain).toHaveBeenCalledWith(pending.id)

    vi.mocked(fetch).mockReset().mockResolvedValueOnce(response(serverItem))
    await syncOfflineOperations()

    expect(fetch).toHaveBeenCalledOnce()
    expect(fetch).toHaveBeenCalledWith('/api/v1/items/item-1', expect.anything())
    expect(offline.completeQueuedUpdate).toHaveBeenCalledWith(pending.id, serverItem, item.id)
  })

  it('rebase un PUT incertain seulement sur les champs modifiés localement', async () => {
    const amount = { type: 'amount', amount: 250 }
    const changedLabel = { type: 'text', text: 'Lait bio' }
    const pending = {
      id: 'op-uncertain',
      kind: 'update' as const,
      item: {
        ...item,
        fields: { cost: amount, label: { type: 'text', text: 'Lait' } },
      },
      changes: {
        title: 'Lait bio',
        fields: { cost: amount, label: changedLabel },
      },
      status: 'pending' as const,
      uncertain: true,
    }
    const current = {
      ...item,
      description: 'note distante',
      fields: {
        cost: { type: 'amount', amount: 275 },
        label: { type: 'text', text: 'Lait' },
        remote: { type: 'text', text: 'champ distant' },
      },
      version: 8,
    }
    const saved = {
      ...current,
      title: 'Lait bio',
      fields: { ...current.fields, label: changedLabel },
      version: 9,
    }
    offline.queuedOperations.mockResolvedValueOnce([pending])
    vi.mocked(fetch).mockResolvedValueOnce(response(current)).mockResolvedValueOnce(response(saved))

    await syncOfflineOperations()

    const putBody = JSON.parse(String(vi.mocked(fetch).mock.calls[1]?.[1]?.body))
    expect(putBody).toMatchObject({
      description: 'note distante',
      title: 'Lait bio',
      version: 8,
      fields: {
        cost: { type: 'amount', amount: 275 },
        label: changedLabel,
        remote: { type: 'text', text: 'champ distant' },
      },
    })
    expect(offline.completeQueuedUpdate).toHaveBeenCalledWith(pending.id, saved, item.id)
  })

  it('ne persiste pas un rejeu après changement de compte', async () => {
    offline.queuedOperations.mockResolvedValueOnce([
      { id: 'op-update', kind: 'update', item, changes: { title: 'Lait bio' }, status: 'pending' },
    ])
    let resolveResponse!: (response: Response) => void
    vi.mocked(fetch).mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveResponse = resolve
        }),
    )

    const syncing = syncOfflineOperations()
    await Promise.resolve()
    offline.currentOfflineOwner.mockReturnValue('other@example.test')
    resolveResponse(response({ ...item, title: 'Lait bio', version: 4 }))
    await syncing

    expect(offline.replaceCachedItem).not.toHaveBeenCalled()
    expect(offline.removeOperation).not.toHaveBeenCalled()
  })

  it('rebase les changements ultérieurs sur la version serveur après abandon du conflit', async () => {
    const later = {
      id: 'op-title',
      kind: 'update' as const,
      item: {
        ...item,
        description: 'valeur locale abandonnée',
        fields: {
          stale: { type: 'text', text: 'valeur conflictuelle' },
          edited: { type: 'text', text: 'ancienne valeur' },
        },
        version: 4,
      },
      changes: {
        title: 'Lait bio',
        fields: {
          stale: { type: 'text', text: 'valeur conflictuelle' },
          edited: { type: 'text', text: 'nouvelle valeur' },
        },
      },
      status: 'pending' as const,
      rebase: true,
    }
    const current = {
      ...item,
      description: 'valeur distante',
      fields: {
        stale: { type: 'text', text: 'valeur distante' },
        edited: { type: 'text', text: 'ancienne valeur' },
        other: { type: 'text', text: 'autre valeur distante' },
      },
      version: 8,
    }
    const saved = { ...current, title: 'Lait bio', version: 9 }
    offline.queuedOperations.mockResolvedValueOnce([later])
    vi.mocked(fetch).mockResolvedValueOnce(response(current)).mockResolvedValueOnce(response(saved))

    await syncOfflineOperations()

    const updateBody = JSON.parse(String(vi.mocked(fetch).mock.calls[1]?.[1]?.body))
    expect(vi.mocked(fetch).mock.calls[0]?.[0]).toBe('/api/v1/items/item-1')
    expect(updateBody).toMatchObject({
      description: 'valeur distante',
      title: 'Lait bio',
      version: 8,
      fields: {
        stale: { type: 'text', text: 'valeur distante' },
        edited: { type: 'text', text: 'nouvelle valeur' },
        other: { type: 'text', text: 'autre valeur distante' },
      },
    })
    expect(offline.completeQueuedUpdate).toHaveBeenCalledWith(
      later.id,
      expect.objectContaining({ id: item.id, version: 9 }),
      item.id,
    )
  })

  it('ne met pas en file les erreurs métier comme conflits ou validations', async () => {
    vi.mocked(fetch).mockResolvedValueOnce(response({ detail: 'invalid' }, 422))

    await expect(createOrganizationItem(list.id, 'task', 'Pain')).rejects.toBeInstanceOf(ApiError)
    expect(offline.enqueueCreate).not.toHaveBeenCalled()
  })

  it('refuse de mettre en file les mutations des listes projetées', async () => {
    offline.cachedLists.mockResolvedValueOnce([{ ...list, capability: 'projected' }])
    vi.mocked(fetch).mockRejectedValueOnce(new Error('offline'))

    await expect(createOrganizationItem(list.id, 'task', 'Pain')).rejects.toBeInstanceOf(ApiError)
    expect(offline.enqueueCreate).not.toHaveBeenCalled()
  })
})
