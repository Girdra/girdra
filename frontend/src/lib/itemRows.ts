import type { OrganizationItem } from '@/lib/api'
import { itemTitle, type ChildrenMode } from '@/lib/listViews'

/**
 * A row of the List view: the item, its indentation and what there is to know about its hierarchy.
 */
export type ItemRow = {
  item: OrganizationItem
  /** Display level: 0 for a root row. */
  depth: number
  /** Number of children in the full list, ignoring filters and search. */
  childCount: number
  /** `true` unfolded, `false` folded, `null` without a fold control. */
  expanded: boolean | null
  /** Title of the parent when the row is shown far from it (separate rows, roots only, orphan). */
  parentTitle?: string
}

/**
 * Lays the items out in rows depending on how children are displayed: `separate` keeps the order of
 * the view, `roots` only keeps the roots, `grouped` places each child below its parent and `tree`
 * adds folding. A child whose parent is not displayed (filter, other group) becomes a root row that
 * names its parent.
 */
export function arrangeRows(
  items: OrganizationItem[],
  all: OrganizationItem[],
  mode: ChildrenMode,
  collapsed: ReadonlySet<string> = new Set(),
): ItemRow[] {
  const byId = new Map(all.map((item) => [item.id, item]))
  const childCount = new Map<string, number>()
  for (const item of all)
    if (item.parentId) childCount.set(item.parentId, (childCount.get(item.parentId) ?? 0) + 1)
  const parentTitleOf = (item: OrganizationItem) => {
    const parent = item.parentId ? byId.get(item.parentId) : undefined
    return parent ? itemTitle(parent) : undefined
  }
  const row = (
    item: OrganizationItem,
    depth: number,
    expanded: boolean | null,
    away: boolean,
  ): ItemRow => {
    const parentTitle = away ? parentTitleOf(item) : undefined
    return {
      item,
      depth,
      childCount: childCount.get(item.id) ?? 0,
      expanded,
      ...(parentTitle ? { parentTitle } : {}),
    }
  }

  if (mode === 'roots')
    return items
      .filter((item) => !item.parentId || !byId.has(item.parentId))
      .map((item) => row(item, 0, null, false))
  if (mode === 'separate')
    return items.map((item) => row(item, item.depth ?? 0, null, Boolean(item.parentId)))

  const visible = new Map(items.map((item) => [item.id, item]))
  const children = new Map<string, OrganizationItem[]>()
  const roots: OrganizationItem[] = []
  for (const item of items) {
    if (item.parentId && visible.has(item.parentId)) {
      children.set(item.parentId, [...(children.get(item.parentId) ?? []), item])
    } else roots.push(item)
  }
  const rows: ItemRow[] = []
  const seen = new Set<string>()
  /** The descendants of a folded parent are hidden, not lost. */
  const hide = (item: OrganizationItem) => {
    for (const kid of children.get(item.id) ?? []) {
      if (seen.has(kid.id)) continue
      seen.add(kid.id)
      hide(kid)
    }
  }
  const walk = (item: OrganizationItem, depth: number, away: boolean) => {
    if (seen.has(item.id)) return
    seen.add(item.id)
    const kids = children.get(item.id) ?? []
    const open = !collapsed.has(item.id)
    rows.push(row(item, depth, mode === 'tree' && kids.length ? open : null, away))
    if (mode === 'tree' && !open) return hide(item)
    for (const kid of kids) walk(kid, depth + 1, false)
  }
  for (const item of roots) walk(item, 0, Boolean(item.parentId))
  // a loop in the data must not make items disappear
  for (const item of items) if (!seen.has(item.id)) walk(item, 0, true)
  return rows
}

/** Items whose status belongs to the closed group. */
export function isClosed(
  item: OrganizationItem,
  statuses: Array<{ name: string; group: string }>,
): boolean {
  const status = statuses.find((entry) => entry.name === item.status)
  return status?.group === 'closed'
}
