import type { OrganizationItem } from '@/lib/api'

const isPendingLocally = (item: OrganizationItem) =>
  item.localWritePending === true || item.offlinePending === true

function fromReplica(
  local: OrganizationItem | undefined,
  incoming: OrganizationItem,
): OrganizationItem {
  if (!local) return incoming
  if (isPendingLocally(local) || local.version > incoming.version) return local

  if (incoming.syncSnapshotPartial) {
    if (local.version === incoming.version) return local
    return {
      ...incoming,
      description: local.description,
      syncSnapshotPartial: true,
    }
  }

  if (local.version === incoming.version && !local.syncSnapshotPartial) return local
  return incoming
}

function sameReferences(left: OrganizationItem[], right: OrganizationItem[]) {
  return left.length === right.length && left.every((item, index) => item === right[index])
}

/**
 * Merges the server-owned replica into the visual list without dropping pending
 * local writes or replacing list arrays when their visible items did not change.
 */
export function reconcileReplicaItems(
  current: Record<string, OrganizationItem[]>,
  listIds: Iterable<string>,
  replica: Record<string, OrganizationItem[]>,
  completeReplica = true,
): Record<string, OrganizationItem[]> {
  let next = current

  for (const listId of listIds) {
    const visible = current[listId] ?? []
    const byId = new Map(visible.map((item) => [item.id, item]))
    const incoming = replica[listId] ?? []
    if (!completeReplica && incoming.length === 0) continue
    const incomingIds = new Set(incoming.map((item) => item.id))
    const reconciled = incoming.map((item) => fromReplica(byId.get(item.id), item))

    for (const local of visible) {
      if ((!completeReplica || isPendingLocally(local)) && !incomingIds.has(local.id))
        reconciled.push(local)
    }

    reconciled.sort((left, right) => left.order - right.order || left.id.localeCompare(right.id))
    if (sameReferences(visible, reconciled)) continue
    if (next === current) next = { ...current }
    next[listId] = reconciled
  }

  return next
}
