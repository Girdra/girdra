/**
 * Intent of a drop on a row: move before or after, or become a child. Reference: the `tree-item`
 * hitbox of Atlassian Pragmatic drag and drop splits a row into top ¼ (before), middle ½ (child)
 * and bottom ¼ (after). Girdra reduces the “child” zone so that a drop “more or less below” never
 * creates a link: the edges take 30% of the height each, and the central zone keeps at least
 * `MIN_CHILD_PX` to stay reachable (Fitts; WCAG 2.5.8 recommends targets of at least 24 px, while
 * the height of a row is limited by the layout). The link can also be made without dragging (menu
 * of the row).
 */
export type DropIntent = 'before' | 'child' | 'after'

/** Part of the row height given to each edge for moving. */
export const EDGE_RATIO = 0.3
/** Minimum height of the “child” zone, in CSS pixels. */
export const MIN_CHILD_PX = 14

export function dropIntent(offsetY: number, height: number, canNest = true): DropIntent {
  if (height <= 0) return offsetY < 0 ? 'before' : 'after'
  const half = height / 2
  if (!canNest) return offsetY < half ? 'before' : 'after'
  const edge = Math.max(0, Math.min(height * EDGE_RATIO, (height - MIN_CHILD_PX) / 2))
  if (offsetY < edge) return 'before'
  if (offsetY > height - edge) return 'after'
  return 'child'
}
