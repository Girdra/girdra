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
  name: 'Groceries',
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
  title: 'Milk',
  description: '',
  status: 'To do',
  order: 0,
  version: 3,
}

const response = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })

describe('offline API', () => {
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

  it('serves the lists cached recently when the network is unavailable', async () => {
    vi.mocked(fetch).mockRejectedValueOnce(new Error('offline'))

    await expect(listOrganizationLists()).resolves.toEqual([list])
  })

  it('serves the cached items when offline', async () => {
    vi.mocked(fetch).mockRejectedValueOnce(new Error('offline'))

    await expect(listOrganizationItems(list.id)).resolves.toEqual([item])
  })

  it('routes the public method of the items to the offline cache', async () => {
    vi.mocked(fetch).mockRejectedValueOnce(new Error('offline'))

    await expect(api.listOrganizationItems(list.id)).resolves.toEqual([item])
  })

  it('also returns the pending local projection after a successful REST GET', async () => {
    const serverItems = [item]
    const projectedItems = [{ ...item, title: 'Organic milk', offlinePending: true }]
    offline.cacheListItems.mockResolvedValueOnce(projectedItems)
    vi.mocked(fetch).mockResolvedValueOnce(response(serverItems))

    await expect(listOrganizationItems(list.id)).resolves.toEqual(projectedItems)
    expect(offline.cacheListItems).toHaveBeenCalledWith(list.id, serverItems)
  })

  it('queues an offline creation with a stable temporary id', async () => {
    vi.mocked(fetch).mockRejectedValueOnce(new Error('offline'))

    const created = await createOrganizationItem(list.id, 'task', 'Pain')
    const requestBody = JSON.parse(String(vi.mocked(fetch).mock.calls[0]?.[1]?.body))

    expect(created).toMatchObject({ listId: list.id, title: 'Pain', version: 0 })
    expect(requestBody.idempotencyKey).toBe(created.id)
    expect(offline.enqueueCreate).toHaveBeenCalledWith(created)
  })

  it('queues an offline update with an optimistic version', async () => {
    vi.mocked(fetch).mockRejectedValueOnce(new Error('offline'))

    const updated = await saveOrganizationItem(item, { title: 'Semi-skimmed milk' })

    expect(updated).toMatchObject({ id: item.id, title: 'Semi-skimmed milk', version: 4 })
    expect(offline.enqueueUpdate).toHaveBeenCalledWith(item, { title: 'Semi-skimmed milk' }, true)
  })

  it('reconciles an initial PUT whose network answer was lost', async () => {
    const changes = { title: 'Organic milk' }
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

  it('queues an edit of a temporary creation even when the network comes back before the replay', async () => {
    const temporaryId = 'offline-create-pending'
    const temporaryItem = { ...item, id: temporaryId, version: 0, offlinePending: true }
    offline.hasPendingOrCompletedCreate.mockResolvedValueOnce(true)

    await saveOrganizationItem(temporaryItem, { title: 'Wholewheat bread' })

    expect(fetch).not.toHaveBeenCalled()
    expect(offline.enqueueUpdate).toHaveBeenCalledWith(temporaryItem, { title: 'Wholewheat bread' })
  })

  it('keeps and reports a mutation whose version conflicts on replay', async () => {
    offline.queuedOperations.mockResolvedValueOnce([
      { id: 'op-1', kind: 'update', item, changes: { title: 'Organic milk' }, status: 'pending' },
    ])
    vi.mocked(fetch).mockResolvedValueOnce(response({ detail: 'conflict' }, 409))

    await syncOfflineOperations()

    expect(offline.markOperationConflict).toHaveBeenCalledWith('op-1')
    expect(offline.removeOperation).not.toHaveBeenCalled()
  })

  it('replays the creations with their same idempotency key', async () => {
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

  it('keeps the creation intent unchanged and replays its edit on the server id', async () => {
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
      changes: { title: 'Wholewheat bread' },
      status: 'pending' as const,
    }
    const created = { ...item, id: 'server-item', title: 'Pain', version: 1 }
    const saved = { ...created, title: 'Wholewheat bread', version: 2 }
    offline.queuedOperations.mockResolvedValueOnce([pendingCreate, pendingUpdate])
    vi.mocked(fetch)
      .mockResolvedValueOnce(response(created, 201))
      .mockResolvedValueOnce(response(saved))

    await syncOfflineOperations()

    const createBody = JSON.parse(String(vi.mocked(fetch).mock.calls[0]?.[1]?.body))
    const updateBody = JSON.parse(String(vi.mocked(fetch).mock.calls[1]?.[1]?.body))
    expect(createBody).toMatchObject({ idempotencyKey: temporaryId, title: 'Pain' })
    expect(vi.mocked(fetch).mock.calls[1]?.[0]).toBe('/api/v1/items/server-item')
    expect(updateBody).toMatchObject({ title: 'Wholewheat bread', version: 1 })
    expect(offline.completeQueuedCreate).toHaveBeenCalledWith(temporaryId, temporaryId, created)
    expect(offline.completeQueuedUpdate).toHaveBeenCalledWith(pendingUpdate.id, saved, temporaryId)
  })

  it('replays a creation whose answer was lost before its local edit without a collision', async () => {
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
      changes: { title: 'Wholewheat bread' },
      status: 'pending' as const,
    }
    const created = { ...item, id: 'server-item', title: 'Pain', version: 1 }
    const saved = { ...created, title: 'Wholewheat bread', version: 2 }
    offline.queuedOperations
      .mockResolvedValueOnce([pendingCreate])
      .mockResolvedValueOnce([pendingCreate, pendingUpdate])
    vi.mocked(fetch).mockImplementationOnce(async () => {
      // The server created the item, but the response was lost on the way.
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
    expect(updateBody).toMatchObject({ title: 'Wholewheat bread', version: 1 })
    expect(offline.completeQueuedCreate).toHaveBeenCalledWith(temporaryId, temporaryId, created)
    expect(offline.completeQueuedUpdate).toHaveBeenCalledWith(pendingUpdate.id, saved, temporaryId)
  })

  it('replays the updates with their queued optimistic version', async () => {
    offline.queuedOperations.mockResolvedValueOnce([
      {
        id: 'op-update',
        kind: 'update',
        item,
        changes: { title: 'Organic milk' },
        status: 'pending',
      },
    ])
    vi.mocked(fetch).mockResolvedValueOnce(response({ ...item, title: 'Organic milk', version: 4 }))

    await syncOfflineOperations()

    expect(fetch).toHaveBeenCalledOnce()
    const requestBody = JSON.parse(String(vi.mocked(fetch).mock.calls[0]?.[1]?.body))
    expect(requestBody).toMatchObject({ title: 'Organic milk', version: 3 })
    expect(offline.completeQueuedUpdate).toHaveBeenCalledWith(
      'op-update',
      expect.objectContaining({ id: item.id, version: 4 }),
      item.id,
    )
  })

  it('completes an uncertain PUT when a read confirms its lost answer', async () => {
    const pending = {
      id: 'op-lost-response',
      kind: 'update' as const,
      item,
      changes: { title: 'Organic milk' },
      status: 'pending' as const,
    }
    const uncertain = { ...pending, uncertain: true }
    let serverItem = item
    offline.queuedOperations.mockResolvedValueOnce([pending]).mockResolvedValueOnce([uncertain])
    vi.mocked(fetch).mockImplementationOnce(async (_input, init) => {
      if (init?.method === 'PUT') serverItem = { ...item, title: 'Organic milk', version: 4 }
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

  it('rebases an uncertain PUT only on the fields changed locally', async () => {
    const amount = { type: 'amount', amount: 250 }
    const changedLabel = { type: 'text', text: 'Organic milk' }
    const pending = {
      id: 'op-uncertain',
      kind: 'update' as const,
      item: {
        ...item,
        fields: { cost: amount, label: { type: 'text', text: 'Milk' } },
      },
      changes: {
        title: 'Organic milk',
        fields: { cost: amount, label: changedLabel },
      },
      status: 'pending' as const,
      uncertain: true,
    }
    const current = {
      ...item,
      description: 'remote note',
      fields: {
        cost: { type: 'amount', amount: 275 },
        label: { type: 'text', text: 'Milk' },
        remote: { type: 'text', text: 'champ distant' },
      },
      version: 8,
    }
    const saved = {
      ...current,
      title: 'Organic milk',
      fields: { ...current.fields, label: changedLabel },
      version: 9,
    }
    offline.queuedOperations.mockResolvedValueOnce([pending])
    vi.mocked(fetch).mockResolvedValueOnce(response(current)).mockResolvedValueOnce(response(saved))

    await syncOfflineOperations()

    const putBody = JSON.parse(String(vi.mocked(fetch).mock.calls[1]?.[1]?.body))
    expect(putBody).toMatchObject({
      description: 'remote note',
      title: 'Organic milk',
      version: 8,
      fields: {
        cost: { type: 'amount', amount: 275 },
        label: changedLabel,
        remote: { type: 'text', text: 'champ distant' },
      },
    })
    expect(offline.completeQueuedUpdate).toHaveBeenCalledWith(pending.id, saved, item.id)
  })

  it('does not persist a replay after a change of account', async () => {
    offline.queuedOperations.mockResolvedValueOnce([
      {
        id: 'op-update',
        kind: 'update',
        item,
        changes: { title: 'Organic milk' },
        status: 'pending',
      },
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
    resolveResponse(response({ ...item, title: 'Organic milk', version: 4 }))
    await syncing

    expect(offline.replaceCachedItem).not.toHaveBeenCalled()
    expect(offline.removeOperation).not.toHaveBeenCalled()
  })

  it('rebases the later changes on the server version after the conflict is discarded', async () => {
    const later = {
      id: 'op-title',
      kind: 'update' as const,
      item: {
        ...item,
        description: 'discarded local value',
        fields: {
          stale: { type: 'text', text: 'conflicting value' },
          edited: { type: 'text', text: 'old value' },
        },
        version: 4,
      },
      changes: {
        title: 'Organic milk',
        fields: {
          stale: { type: 'text', text: 'conflicting value' },
          edited: { type: 'text', text: 'new value' },
        },
      },
      status: 'pending' as const,
      rebase: true,
    }
    const current = {
      ...item,
      description: 'remote value',
      fields: {
        stale: { type: 'text', text: 'remote value' },
        edited: { type: 'text', text: 'old value' },
        other: { type: 'text', text: 'other remote value' },
      },
      version: 8,
    }
    const saved = { ...current, title: 'Organic milk', version: 9 }
    offline.queuedOperations.mockResolvedValueOnce([later])
    vi.mocked(fetch).mockResolvedValueOnce(response(current)).mockResolvedValueOnce(response(saved))

    await syncOfflineOperations()

    const updateBody = JSON.parse(String(vi.mocked(fetch).mock.calls[1]?.[1]?.body))
    expect(vi.mocked(fetch).mock.calls[0]?.[0]).toBe('/api/v1/items/item-1')
    expect(updateBody).toMatchObject({
      description: 'remote value',
      title: 'Organic milk',
      version: 8,
      fields: {
        stale: { type: 'text', text: 'remote value' },
        edited: { type: 'text', text: 'new value' },
        other: { type: 'text', text: 'other remote value' },
      },
    })
    expect(offline.completeQueuedUpdate).toHaveBeenCalledWith(
      later.id,
      expect.objectContaining({ id: item.id, version: 9 }),
      item.id,
    )
  })

  it('does not queue the business errors such as conflicts or validations', async () => {
    vi.mocked(fetch).mockResolvedValueOnce(response({ detail: 'invalid' }, 422))

    await expect(createOrganizationItem(list.id, 'task', 'Pain')).rejects.toBeInstanceOf(ApiError)
    expect(offline.enqueueCreate).not.toHaveBeenCalled()
  })

  it('refuses to queue the mutations of the projected lists', async () => {
    offline.cachedLists.mockResolvedValueOnce([{ ...list, capability: 'projected' }])
    vi.mocked(fetch).mockRejectedValueOnce(new Error('offline'))

    await expect(createOrganizationItem(list.id, 'task', 'Pain')).rejects.toBeInstanceOf(ApiError)
    expect(offline.enqueueCreate).not.toHaveBeenCalled()
  })
})
