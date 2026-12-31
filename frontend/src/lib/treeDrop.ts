import { dropIntent } from '@/lib/dropIntent'

/**
 * Intent of a drop in the Space → Folder → List tree. Same logic as the List view (`dropIntent`): a
 * drop is “before”, “after” or “inside”. An element of the same type as the target row (list on
 * list, folder on folder, space on space) goes before or after: top half / bottom half, without an
 * “inside” zone. An element that can be placed in the target row (list on folder or space, folder
 * on space) goes inside over the whole height of the row: the rows of a tree are low (≈ 28 px), a
 * central zone would not leave a reachable target. Everything else is refused (`null`): the browser
 * does not show a possible drop.
 */
export type TreeKind = 'space' | 'folder' | 'list'
export type TreeDrop = 'before' | 'after' | 'inside'

/** What a row of a given type can contain. */
const CONTAINS: Record<TreeKind, TreeKind[]> = {
  space: ['folder', 'list'],
  folder: ['list'],
  list: [],
}

export function treeDropIntent(
  source: TreeKind,
  target: TreeKind,
  offsetY: number,
  height: number,
): TreeDrop | null {
  if (source === target) {
    // Without a measure (no layout), the former behavior is kept: place before the target.
    if (height <= 0) return 'before'
    return dropIntent(offsetY, height, false) === 'before' ? 'before' : 'after'
  }
  return CONTAINS[target].includes(source) ? 'inside' : null
}

/**
 * Final index of the moved element among its siblings (already in order, itself included) so that
 * it lands before or after the target. `null` when nothing changes.
 */
export function finalIndex(from: number, to: number, position: 'before' | 'after'): number | null {
  if (from < 0 || to < 0 || from === to) return null
  let index = position === 'after' ? to + 1 : to
  if (from < index) index -= 1
  return index === from ? null : index
}
