import type { ComputedRef, Ref } from 'vue'
import { useSortable } from '@/composables/useSortable'
import type { OrganizationItem } from '@/lib/api'
import { itemTitle, type ItemGroup, type ViewState } from '@/lib/listViews'
import { groupZone } from '@/lib/zones'
import { t } from '@/i18n'

/**
 * Drag and drop of the rows of the List view, with its keyboard alternative (see `useSortable`).
 */
export function useListSortable(deps: {
  groups: ComputedRef<ItemGroup[]>
  listItems: ComputedRef<OrganizationItem[]>
  viewState: Ref<ViewState>
  manualOrder: ComputedRef<boolean>
  editable: (item: OrganizationItem) => boolean
  dragIds?: (id: string) => string[]
  /**
   * Attaches the items to a parent, or puts them back at the first level with an empty string
   * (depth, rights and cycles are checked again by the server).
   */
  setParent?: (items: OrganizationItem[], parentId: string) => void
  move: (
    items: OrganizationItem[],
    groupValue: string,
    index: number,
    column: OrganizationItem[],
  ) => void
}) {
  const { groups: groupedItems, listItems, viewState, manualOrder, editable } = deps
  const moveItems = deps.move
  const byId = (id: string) => listItems.value.find((entry) => entry.id === id)
  /** True if `id` is `ancestorId` or one of its descendants (safeguard against cycles). */
  const isWithin = (id: string, ancestorId: string) => {
    const seen = new Set<string>()
    for (
      let current = byId(id);
      current && !seen.has(current.id);
      current = byId(current.parentId ?? '')
    ) {
      if (current.id === ancestorId) return true
      seen.add(current.id)
    }
    return false
  }
  /**
   * Positions only make sense if the rows follow the order of the list (separate rows or roots
   * only), grouped by a criterion that can receive them. Otherwise (tree, children below their
   * parent, other grouping) only the parent/child link remains.
   */
  const positional = (id: string) => {
    const item = byId(id)
    const groupBy = viewState.value.groupBy
    const flat = viewState.value.children === 'separate' || viewState.value.children === 'roots'
    return (
      Boolean(item) &&
      flat &&
      editable(item!) &&
      ['status', 'type', 'dueAt', ''].includes(groupBy) &&
      (!item!.sourceRef || groupBy === 'status' || groupBy === '')
    )
  }
  return useSortable({
    zones: () => groupedItems.value.map((group) => groupZone(group.key)),
    count: (zone) =>
      groupedItems.value.find((group) => groupZone(group.key) === zone)?.items.length ?? 0,
    canDrag: (id) => {
      if (positional(id)) return true
      const item = byId(id)
      return Boolean(deps.setParent && item && !item.sourceRef && editable(item))
    },
    nestOnly: (id) => !positional(id),
    // Shift+←: the grandparent becomes the parent (empty string: first level).
    outdent: (id) => {
      const item = byId(id)
      if (!item?.parentId) return null
      return byId(item.parentId)?.parentId ?? ''
    },
    // Parent/child link: only on the center of a row, never for a drop “below”.
    nestable: (id, targetId) => {
      const item = byId(id)
      const target = byId(targetId)
      return (
        Boolean(deps.setParent && item && target) &&
        !item!.sourceRef &&
        !target!.sourceRef &&
        !target!.archivedAt &&
        item!.listId === target!.listId &&
        item!.parentId !== target!.id &&
        !isWithin(target!.id, item!.id)
      )
    },
    dragIds: (id) => deps.dragIds?.(id) ?? [id],
    label: (id) => {
      const item = listItems.value.find((entry) => entry.id === id)
      return item ? t('rows.named', { title: itemTitle(item) }) : t('rows.one')
    },
    zoneLabel: (zone) =>
      t('rows.groupZone', {
        group: groupedItems.value.find((group) => groupZone(group.key) === zone)?.label ?? '',
      }),
    onDrop: (drop) => {
      if (drop.parentId !== undefined) {
        const ids = new Set(drop.ids ?? [drop.id])
        const children = listItems.value.filter((entry) => ids.has(entry.id) && editable(entry))
        if (children.length) deps.setParent?.(children, drop.parentId)
        return
      }
      const item = listItems.value.find((entry) => entry.id === drop.id)
      const target = groupedItems.value.find((group) => groupZone(group.key) === drop.to)
      if (!item || !target) return
      const groupBy = viewState.value.groupBy
      const value = groupBy ? target.key : item.status
      if (!manualOrder.value && drop.from === drop.to) return
      const ids = new Set(drop.ids ?? [drop.id])
      const moving = listItems.value.filter((entry) => ids.has(entry.id) && editable(entry))
      if (!moving.length || (groupBy === 'type' && !value)) return
      const column = target.items
      const siblings = column.filter((entry) => !ids.has(entry.id))
      const index = Math.max(0, Math.min(drop.index, siblings.length))
      moveItems(
        moving,
        groupBy === 'status' || groupBy === 'type' || groupBy === 'dueAt' ? value : item.status,
        index,
        siblings,
      )
    },
  })
}
