import type { OrganizationItem } from '@/lib/api'

/**
 * Merge a response into a list that may already contain the item from an SSE
 * reload triggered before the creating request completed.
 */
export function upsertItemById(
  itemsByList: Record<string, OrganizationItem[]>,
  item: OrganizationItem,
): Record<string, OrganizationItem[]> {
  const current = itemsByList[item.listId] ?? []
  const next: OrganizationItem[] = []
  let inserted = false

  for (const existing of current) {
    if (existing.id !== item.id) {
      next.push(existing)
    } else if (!inserted) {
      next.push(item)
      inserted = true
    }
  }

  if (!inserted) next.push(item)

  return { ...itemsByList, [item.listId]: next }
}

/**
 * Items of a light list (without a description): each is marked as partial, unless a full read of
 * the same version is known, whose description is then used.
 */
export function markSummaryItems(
  incoming: OrganizationItem[],
  known: readonly OrganizationItem[] | undefined,
): OrganizationItem[] {
  const knownById = new Map((known ?? []).filter(Boolean).map((item) => [item.id, item]))

  return incoming.map((item) => {
    if (!item) return item
    const previous = knownById.get(item.id)
    if (previous && previous.version === item.version && !previous.syncSnapshotPartial) {
      const { syncSnapshotPartial: _partial, ...rest } = item
      return { ...rest, description: previous.description }
    }

    return { ...item, syncSnapshotPartial: true }
  })
}
