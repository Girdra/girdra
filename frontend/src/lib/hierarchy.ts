import type { OrganizationItem } from '@/lib/api'
import { t } from '@/i18n'

/** Ids of all the descendants of an item (children, grandchildren…). */
export function descendantIds(items: OrganizationItem[], id: string): Set<string> {
  const children = new Map<string, string[]>()
  for (const item of items) {
    if (!item.parentId) continue
    children.set(item.parentId, [...(children.get(item.parentId) ?? []), item.id])
  }
  const found = new Set<string>()
  const queue = [...(children.get(id) ?? [])]
  while (queue.length) {
    const next = queue.shift()!
    if (found.has(next)) continue
    found.add(next)
    queue.push(...(children.get(next) ?? []))
  }
  return found
}

/**
 * Items that can become the parent of `item`: those of its list, except itself and its descendants
 * (the server refuses cycles), in the order of the list.
 */
export function parentCandidates(
  items: OrganizationItem[],
  item: OrganizationItem,
): OrganizationItem[] {
  const excluded = descendantIds(items, item.id)
  return items.filter(
    (entry) => entry.listId === item.listId && entry.id !== item.id && !excluded.has(entry.id),
  )
}

/** Siblings of an item (same list, same parent, same status) in the order of the list. */
export function siblingsOf(items: OrganizationItem[], item: OrganizationItem): OrganizationItem[] {
  return items
    .filter(
      (entry) =>
        entry.listId === item.listId &&
        (entry.parentId ?? '') === (item.parentId ?? '') &&
        entry.status === item.status,
    )
    .sort((a, b) => a.order - b.order)
}

/** Can `item` be moved up or down among its siblings? */
export function siblingPosition(items: OrganizationItem[], item: OrganizationItem) {
  const siblings = siblingsOf(items, item)
  const index = siblings.findIndex((entry) => entry.id === item.id)
  return { canUp: index > 0, canDown: index >= 0 && index < siblings.length - 1 }
}

/** Chain of parents of an item, from the closest to the root (stops on a cycle). */
export function ancestorsOf(items: OrganizationItem[], item: OrganizationItem): OrganizationItem[] {
  const byId = new Map(items.map((entry) => [entry.id, entry]))
  const chain: OrganizationItem[] = []
  const seen = new Set([item.id])
  let parent = item.parentId ? byId.get(item.parentId) : undefined
  while (parent && !seen.has(parent.id)) {
    chain.push(parent)
    seen.add(parent.id)
    parent = parent.parentId ? byId.get(parent.parentId) : undefined
  }
  return chain
}

export type ParentChoice = {
  item: OrganizationItem
  /** Level of the item in the tree, for the indentation. */
  level: number
  /** Reason why this item cannot become the parent, otherwise `undefined`. */
  reason?: string
}

/**
 * All the items of the list, in tree order, with the reason that forbids a choice: the item itself,
 * its descendants (cycle) or a business source that cannot be changed.
 */
export function parentChoices(items: OrganizationItem[], item: OrganizationItem): ParentChoice[] {
  const descendants = descendantIds(items, item.id)
  const inList = items.filter((entry) => entry.listId === item.listId)
  const ids = new Set(inList.map((entry) => entry.id))
  const children = new Map<string, OrganizationItem[]>()
  const roots: OrganizationItem[] = []
  for (const entry of inList) {
    if (entry.parentId && ids.has(entry.parentId)) {
      children.set(entry.parentId, [...(children.get(entry.parentId) ?? []), entry])
    } else roots.push(entry)
  }
  const out: ParentChoice[] = []
  const visited = new Set<string>()
  const walk = (entry: OrganizationItem, level: number) => {
    if (visited.has(entry.id)) return
    visited.add(entry.id)
    const reason =
      entry.id === item.id
        ? t('parentDialog.isSelf')
        : descendants.has(entry.id)
          ? t('parentDialog.isDescendant')
          : undefined
    out.push({ item: entry, level, ...(reason ? { reason } : {}) })
    for (const child of children.get(entry.id) ?? []) walk(child, level + 1)
  }
  for (const root of roots) walk(root, 0)
  return out
}
