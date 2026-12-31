import { ref, type Ref } from 'vue'
import { toggleAssignee } from '@/lib/assignees'
import {
  api,
  ApiError,
  type CustomValue,
  type ItemBulkChanges,
  type ItemChanges,
  type ListStatus,
  type OrganizationItem,
} from '@/lib/api'
import { completionFor } from '@/lib/board'
import { dayFromNow } from '@/lib/dates'
import { siblingsOf } from '@/lib/hierarchy'
import { upsertItemById } from '@/lib/itemCollection'
import { planOrder } from '@/lib/itemOrder'
import { t } from '@/i18n'

type ItemsByList = Record<string, OrganizationItem[]>

/** An item backed by a business resource gets its title, status and date from that source. */
export const isLocalItem = (item: OrganizationItem) => !item.sourceRef

/** Shows `changes` on an item before the server has confirmed them. */
function applyLocally(item: OrganizationItem, changes: ItemChanges): OrganizationItem {
  const { dueAt, completedAt, ...rest } = changes
  const next: OrganizationItem = { ...item, ...rest }
  if (dueAt === null) delete next.dueAt
  else if (dueAt !== undefined) next.dueAt = dueAt
  if (completedAt === null) delete next.completedAt
  else if (completedAt !== undefined) next.completedAt = completedAt
  return next
}

const dayToDueAt = (day: string) => (day ? `${day}T00:00:00Z` : null)

/**
 * Edits of items shown in a list: status, rank, title and due date. Each change is
 * applied at once and rolled back if the server refuses it; a version conflict
 * reloads the list instead of overwriting someone else's change.
 */
export function useItemActions(options: {
  items: Ref<ItemsByList>
  statuses: () => ListStatus[]
  reload: () => Promise<void>
}) {
  const notice = ref('')
  const pending = ref(false)

  const read = (listId: string, id: string) =>
    options.items.value[listId]?.find((item) => item.id === id)

  function write(item: OrganizationItem, pendingWrite = false) {
    const next = { ...item }
    if (pendingWrite) next.localWritePending = true
    else delete next.localWritePending
    options.items.value = upsertItemById(options.items.value, next)
  }

  function clearPendingWrites(items: OrganizationItem[]) {
    for (const item of items) {
      const current = read(item.listId, item.id)
      if (current?.localWritePending) write(current)
    }
  }

  async function bulkUpdate(
    items: OrganizationItem[],
    changes: ItemBulkChanges,
    orders: Record<string, number> = {},
  ) {
    if (!items.length) return false
    if (items.some((item) => !isLocalItem(item))) {
      notice.value = t('itemActions.readOnlySelection')
      return false
    }

    notice.value = ''
    pending.value = true
    const snapshotById = new Map(items.map((item) => [item.id, read(item.listId, item.id) ?? item]))
    const listId = items[0]!.listId
    const listItems = options.items.value[listId] ?? []
    for (const id of Object.keys(orders)) {
      const item = listItems.find((entry) => entry.id === id)
      if (item) snapshotById.set(id, item)
    }
    const snapshots = [...snapshotById.values()]
    try {
      for (const item of snapshots) {
        const { fields, ...itemChanges } = changes
        const next = applyLocally(item, itemChanges)
        if (orders[item.id] !== undefined) next.order = orders[item.id]!
        if (fields) {
          const merged = { ...item.fields }
          for (const [id, value] of Object.entries(fields)) {
            if (value) merged[id] = value
            else delete merged[id]
          }
          next.fields = merged
        }
        write(next, true)
      }

      const saved = await api.bulkUpdateOrganizationItems(
        snapshots[0]!.listId,
        snapshots.map(({ id, version }) => ({
          id,
          version,
          ...(orders[id] !== undefined ? { order: orders[id] } : {}),
        })),
        changes,
      )
      const versions = new Map(saved.items.map((item) => [item.id, item]))
      for (const item of snapshots) {
        const result = versions.get(item.id)
        const current = read(item.listId, item.id)
        if (!result || !current) continue
        const next = { ...current, version: result.version }
        next.order = result.order
        if (result.completedAt) next.completedAt = result.completedAt
        else delete next.completedAt
        write(next)
      }
      clearPendingWrites(snapshots)
      if (saved.reload) await options.reload()
      return true
    } catch (cause) {
      if (cause instanceof ApiError && cause.status === 409) {
        notice.value = t('itemActions.selectionConflict')
      } else {
        notice.value = t('itemActions.selectionFailed')
      }
      clearPendingWrites(snapshots)
      await options.reload()
      return false
    } finally {
      pending.value = false
    }
  }

  async function guarded<T>(
    action: () => Promise<T>,
    failure: string,
    pendingItems: OrganizationItem[] = [],
  ): Promise<T | undefined> {
    pending.value = true
    notice.value = ''
    try {
      return await action()
    } catch (cause) {
      if (cause instanceof ApiError && cause.status === 409) {
        notice.value = t('itemActions.conflict')
      } else notice.value = failure
      clearPendingWrites(pendingItems)
      await options.reload()
      return undefined
    } finally {
      pending.value = false
    }
  }

  /** Saves changes to one item, shown immediately and confirmed by the server. */
  async function patch(item: OrganizationItem, changes: ItemChanges, failure: string) {
    write(applyLocally(item, changes), true)
    const saved = await guarded(() => api.saveOrganizationItem(item, changes), failure, [item])
    if (saved) write(saved)
    return saved
  }

  const setStatus = (item: OrganizationItem, status: string) => {
    if (!isLocalItem(item) || item.status === status) return Promise.resolve(undefined)
    return patch(
      item,
      { status, completedAt: completionFor(options.statuses(), status) },
      t('itemActions.statusFailed'),
    )
  }

  const rename = (item: OrganizationItem, title: string) => {
    const next = title.trim()
    if (!isLocalItem(item) || !next || next === item.title) return Promise.resolve(undefined)
    return patch(item, { title: next }, t('itemActions.renameFailed'))
  }

  /** `day` is `AAAA-MM-JJ`, or empty to clear the due date. */
  const setDueDay = (item: OrganizationItem, day: string) => {
    if (!isLocalItem(item)) return Promise.resolve(undefined)
    const dueAt = dayToDueAt(day)
    if ((item.dueAt ?? null) === dueAt || (!item.dueAt && dueAt === null))
      return Promise.resolve(undefined)
    return patch(item, { dueAt }, t('itemActions.dueDateFailed'))
  }

  /** Sets or clears (`null`) the value of a custom field. */
  const setField = (item: OrganizationItem, fieldId: string, value: CustomValue | null) => {
    if (!isLocalItem(item)) return Promise.resolve(undefined)
    const fields = { ...item.fields }
    if (value) fields[fieldId] = value
    else delete fields[fieldId]
    return patch(item, { fields }, t('itemActions.fieldFailed'))
  }

  /**
   * Drops an item at `index` of a column. `column` is that column in display order,
   * the moved item included when it already belongs to it.
   */
  async function place(
    item: OrganizationItem,
    status: string,
    index: number,
    column: OrganizationItem[],
  ) {
    if (!isLocalItem(item)) return undefined
    const siblings = column.filter((entry) => entry.id !== item.id)
    const unchanged =
      item.status === status && column.findIndex((entry) => entry.id === item.id) === index
    if (unchanged) return undefined

    const plan = planOrder(
      siblings.map((entry) => ({ id: entry.id, order: entry.order })),
      index,
    )
    const moved: ItemChanges =
      item.status === status
        ? { order: plan.order }
        : {
            status,
            order: plan.order,
            completedAt: completionFor(options.statuses(), status),
          }
    const targetOrders = new Map(plan.rebalance.map((ranked) => [ranked.id, ranked.order]))
    targetOrders.set(item.id, plan.order)
    const snapshots = [
      item,
      ...plan.rebalance.flatMap((ranked) => {
        const sibling = read(item.listId, ranked.id)
        return sibling ? [sibling] : []
      }),
    ]

    for (const original of snapshots) {
      const changes = original.id === item.id ? moved : {}
      const next = applyLocally(original, changes)
      const order = targetOrders.get(original.id)
      if (order !== undefined) next.order = order
      write(next, true)
    }

    return guarded(
      async () => {
        const result = await api.bulkUpdateOrganizationItems(
          item.listId,
          snapshots.map((original) => ({
            id: original.id,
            version: original.version,
            order: targetOrders.get(original.id)!,
          })),
          moved.status !== undefined ? { status: moved.status } : {},
        )
        const confirmed = new Map(result.items.map((entry) => [entry.id, entry]))
        let saved: OrganizationItem | undefined
        for (const original of snapshots) {
          const resultItem = confirmed.get(original.id)
          const current = read(original.listId, original.id)
          if (!resultItem || !current) continue
          const next: OrganizationItem = {
            ...current,
            version: resultItem.version,
            order: resultItem.order,
          }
          if (resultItem.completedAt) next.completedAt = resultItem.completedAt
          else delete next.completedAt
          write(next)
          if (original.id === item.id) saved = next
        }
        clearPendingWrites(snapshots)
        if (result.reload) await options.reload()
        return saved ?? read(item.listId, item.id)
      },
      t('itemActions.moveFailed'),
      snapshots,
    )
  }

  /** Moves the item up or down one rank among its siblings (same parent, same status). */
  function moveAmongSiblings(item: OrganizationItem, direction: -1 | 1) {
    const siblings = siblingsOf(options.items.value[item.listId] ?? [], item)
    const index = siblings.findIndex((entry) => entry.id === item.id)
    const target = index + direction
    if (index < 0 || target < 0 || target >= siblings.length) return Promise.resolve(undefined)
    return place(item, item.status, target, siblings)
  }

  /** Quick add: the new item goes at the end of its column. */
  async function create(listId: string, title: string, type: string, status: string) {
    const created = await guarded(async () => {
      const item = await api.createOrganizationItem(listId, type, title.trim())
      if (!status || item.status === status) return item
      return api.saveOrganizationItem(item, {
        status,
        completedAt: completionFor(options.statuses(), status),
      })
    }, t('item.addFailed'))
    if (created) options.items.value = upsertItemById(options.items.value, created)
    return created
  }

  const setType = (item: OrganizationItem, type: string) => {
    if (!isLocalItem(item) || item.type === type) return Promise.resolve(undefined)
    return patch(item, { type }, t('itemActions.typeFailed'))
  }

  const setOwner = (item: OrganizationItem, owner: string) => {
    if (!isLocalItem(item) || (item.owner ?? '') === owner) return Promise.resolve(undefined)
    return patch(item, { owner }, t('itemActions.assignFailed'))
  }

  /** Adds or removes an assigned person; `''` removes everybody. A refusal restores the state. */
  async function toggleAssigneeOf(item: OrganizationItem, memberId: string) {
    if (!isLocalItem(item)) return undefined
    const assignees = memberId ? toggleAssignee(item.assignees, memberId) : []
    return patch(item, { assignees }, t('itemActions.assignFailed'))
  }

  /** Relative due date: `0` today, `1` tomorrow, `7` in a week (local day). */
  const setDueIn = (item: OrganizationItem, days: number) => setDueDay(item, dayFromNow(days))

  /** Logical archiving: the item leaves the list, its version is checked by the server. */
  async function archive(item: OrganizationItem) {
    if (!isLocalItem(item)) return undefined
    const before = options.items.value
    options.items.value = {
      ...before,
      [item.listId]: (before[item.listId] ?? []).filter((entry) => entry.id !== item.id),
    }
    const archived = await guarded(
      () => api.archiveOrganizationItem(item),
      t('itemActions.archiveFailed'),
    )
    if (!archived) options.items.value = before
    return archived
  }

  /**
   * Restores an archived item, then reads the list again (rank and hierarchy are computed again).
   */
  async function restore(item: OrganizationItem) {
    const restored = await guarded(
      () => api.restoreOrganizationItem(item),
      t('itemActions.restoreFailed'),
    )
    if (restored) await options.reload()
    return restored
  }

  /**
   * Copies title, description, status, due date and fields; the copy goes to the end of the list.
   */
  async function duplicate(item: OrganizationItem) {
    if (!isLocalItem(item)) return undefined
    const copy = await guarded(async () => {
      // An item from a light list does not have its description: copy it from the server first.
      const source = item.syncSnapshotPartial ? await api.getOrganizationItem(item.id) : item
      const created = await api.createOrganizationItem(
        item.listId,
        item.type,
        t('itemActions.copyName', { title: item.title }),
      )
      return api.saveOrganizationItem(created, {
        description: source.description,
        status: item.status,
        dueAt: item.dueAt ?? null,
        fields: item.fields ?? {},
        ...(item.owner ? { owner: item.owner } : {}),
      })
    }, t('itemActions.duplicateFailed'))
    if (copy) options.items.value = upsertItemById(options.items.value, copy)
    return copy
  }

  /** Changes the list of an item without a parent or children. */
  async function moveToList(item: OrganizationItem, listId: string) {
    if (!isLocalItem(item) || item.listId === listId || item.parentId || item.isParent)
      return undefined
    const moved = await guarded(
      () => api.saveOrganizationItem(item, { listId }),
      t('itemActions.moveFailed'),
    )
    if (moved) {
      const current = options.items.value
      options.items.value = {
        ...current,
        [item.listId]: (current[item.listId] ?? []).filter((entry) => entry.id !== item.id),
      }
      options.items.value = upsertItemById(options.items.value, moved)
    }
    return moved
  }

  /** Attaches the item to a parent, or detaches it (`parentId` absent); the list is read again. */
  async function setParent(item: OrganizationItem, parentId?: string) {
    if (!isLocalItem(item) || (item.parentId ?? '') === (parentId ?? '')) return undefined
    const saved = await guarded(
      () => api.setOrganizationItemParent(item, parentId),
      t('itemActions.parentFailed'),
    )
    if (saved) await options.reload()
    return saved
  }

  /** Creates a sub-item of the same type as its parent, at the end of the list. */
  async function createChild(parent: OrganizationItem, title: string) {
    const created = await guarded(
      () => api.createOrganizationItem(parent.listId, parent.type, title.trim(), parent.id),
      t('itemActions.subitemFailed'),
    )
    if (created) await options.reload()
    return created
  }

  return {
    notice,
    pending,
    setStatus,
    rename,
    setDueDay,
    setDueIn,
    setField,
    setType,
    patch,
    bulkUpdate,
    setOwner,
    toggleAssignee: toggleAssigneeOf,
    place,
    create,
    archive,
    restore,
    duplicate,
    moveToList,
    setParent,
    moveAmongSiblings,
    createChild,
  }
}
