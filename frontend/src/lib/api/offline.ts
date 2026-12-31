import { ApiError, json, query, request } from '@/lib/api/client'
import type { CustomValue, ItemChanges, OrganizationItem } from '@/lib/api'
import {
  type OfflineOperation,
  completeQueuedCreate,
  completeQueuedUpdate,
  currentOfflineOwner,
  markOperationConflict,
  markOperationUncertain,
  queuedOperations,
} from '@/pwa/offlineStore'

let offlineSyncInFlight: Promise<void> | null = null
let offlineSyncOwner = ''

function rebasedItemChanges(
  item: OrganizationItem,
  operation: Extract<OfflineOperation, { kind: 'update' }>,
): ItemChanges {
  if (!operation.changes.fields) return operation.changes
  const before = operation.item.fields ?? {}
  const requested = operation.changes.fields
  const merged = { ...(item.fields ?? {}) }
  for (const fieldId of new Set([...Object.keys(before), ...Object.keys(requested)])) {
    if (JSON.stringify(before[fieldId]) === JSON.stringify(requested[fieldId])) continue
    if (fieldId in requested) merged[fieldId] = requested[fieldId]!
    else delete merged[fieldId]
  }
  return { ...operation.changes, fields: merged }
}

function stableIntentValue(value: unknown): string {
  if (Array.isArray(value)) return `[${value.map(stableIntentValue).join(',')}]`
  if (value && typeof value === 'object') {
    const entries = Object.entries(value as Record<string, unknown>).sort(([a], [b]) =>
      a.localeCompare(b),
    )
    return `{${entries.map(([key, entry]) => `${JSON.stringify(key)}:${stableIntentValue(entry)}`).join(',')}}`
  }
  return JSON.stringify(value) ?? 'undefined'
}

function sameIntentValue(left: unknown, right: unknown): boolean {
  return stableIntentValue(left) === stableIntentValue(right)
}

function sameInstant(left: unknown, right: unknown): boolean {
  if (left === right) return true
  if (typeof left !== 'string' || typeof right !== 'string') return false
  const leftTime = Date.parse(left)
  const rightTime = Date.parse(right)
  return Number.isFinite(leftTime) && leftTime === rightTime
}

export function itemHasOfflineUpdateIntent(
  current: OrganizationItem,
  operation: Extract<OfflineOperation, { kind: 'update' }>,
): boolean {
  for (const [key, value] of Object.entries(operation.changes)) {
    if (key === 'fields') {
      const before = operation.item.fields ?? {}
      const requested = (value ?? {}) as Record<string, CustomValue>
      const currentFields = current.fields ?? {}
      for (const fieldId of new Set([...Object.keys(before), ...Object.keys(requested)])) {
        if (sameIntentValue(before[fieldId], requested[fieldId])) continue
        if (!sameIntentValue(currentFields[fieldId], requested[fieldId])) return false
      }
      continue
    }
    if (key === 'dueAt' || key === 'completedAt') {
      const actual = current[key]
      if (value === null ? actual != null : !sameInstant(actual, value)) return false
      continue
    }
    if (!sameIntentValue(current[key as keyof OrganizationItem], value)) return false
  }
  return true
}

export function syncOfflineOperations(): Promise<void> {
  const owner = currentOfflineOwner()
  if (!owner) return Promise.resolve()
  if (typeof navigator !== 'undefined' && !navigator.onLine) return Promise.resolve()
  if (offlineSyncInFlight) {
    if (offlineSyncOwner === owner) return offlineSyncInFlight
    return offlineSyncInFlight.catch(() => undefined).then(() => syncOfflineOperations())
  }
  offlineSyncOwner = owner
  offlineSyncInFlight = (async () => {
    const operations = await queuedOperations()
    const conflictedItems = new Set(
      operations
        .filter((operation) => operation.status === 'conflict')
        .map((operation) => (operation.kind === 'create' ? operation.id : operation.item.id)),
    )
    const latestItems = new Map<string, OrganizationItem>()
    for (const operation of operations) {
      if (currentOfflineOwner() !== owner) break
      const itemId = operation.kind === 'create' ? operation.id : operation.item.id
      if (operation.status === 'conflict' || conflictedItems.has(itemId)) continue
      try {
        if (operation.kind === 'create') {
          const created = await request<OrganizationItem>(
            `/v1/items${query({ listId: operation.listId })}`,
            json('POST', {
              type: operation.item.type,
              title: operation.item.title,
              description: operation.item.description,
              ...(operation.item.parentId ? { parentId: operation.item.parentId } : {}),
              ...(operation.item.dueAt ? { dueAt: operation.item.dueAt } : {}),
              ...(operation.item.fields ? { fields: operation.item.fields } : {}),
              idempotencyKey: operation.id,
            }),
          )
          if (currentOfflineOwner() !== owner) break
          latestItems.set(operation.id, created)
          await completeQueuedCreate(operation.id, operation.id, created)
        } else {
          const queueItemId = operation.item.id
          const previousSyncItem = latestItems.get(queueItemId)
          const requiresRebase =
            operation.rebase === true ||
            operation.uncertain === true ||
            previousSyncItem !== undefined
          let item = previousSyncItem ?? {
            ...operation.item,
            ...(operation.serverId ? { id: operation.serverId } : {}),
          }
          if (requiresRebase && previousSyncItem === undefined) {
            item = await request<OrganizationItem>(`/v1/items/${encodeURIComponent(item.id)}`)
            if (currentOfflineOwner() !== owner) break
          }
          if (operation.uncertain && itemHasOfflineUpdateIntent(item, operation)) {
            latestItems.set(queueItemId, item)
            await completeQueuedUpdate(operation.id, item, queueItemId)
            continue
          }
          const changes = requiresRebase ? rebasedItemChanges(item, operation) : operation.changes
          const saved = await request<OrganizationItem>(
            `/v1/items/${encodeURIComponent(item.id)}`,
            json('PUT', {
              listId: item.listId,
              type: item.type,
              title: item.title,
              ...(item.syncSnapshotPartial ? {} : { description: item.description ?? '' }),
              status: item.status ?? '',
              order: item.order ?? 0,
              dueAt: item.dueAt ?? null,
              completedAt: item.completedAt ?? null,
              owner: item.owner ?? '',
              ...(item.assignees ? { assignees: item.assignees } : {}),
              fields: item.fields ?? {},
              showPullRequestBadge: item.showPullRequestBadge ?? true,
              ...changes,
              version: item.version,
            }),
          )
          if (currentOfflineOwner() !== owner) break
          latestItems.set(queueItemId, saved)
          await completeQueuedUpdate(operation.id, saved, queueItemId)
        }
      } catch (cause) {
        if (currentOfflineOwner() !== owner) break
        if (operation.kind === 'update' && cause instanceof ApiError && cause.status === 0) {
          await markOperationUncertain(operation.id)
          break
        }
        if (cause instanceof ApiError && cause.status === 409) {
          conflictedItems.add(itemId)
          await markOperationConflict(operation.id)
          continue
        }
        break
      }
    }
  })().finally(() => {
    offlineSyncInFlight = null
    offlineSyncOwner = ''
    if (typeof window !== 'undefined')
      window.dispatchEvent(new Event('girdra-offline-sync-complete'))
  })
  return offlineSyncInFlight
}
