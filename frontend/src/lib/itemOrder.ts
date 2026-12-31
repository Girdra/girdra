/** Gap left between two ranks, so an item can be dropped between neighbours without renumbering. */
export const ORDER_STEP = 1024

export type Ranked = { id: string; order: number }
export type OrderPlan = {
  /** Rank of the moved item. */
  order: number
  /** Siblings to renumber first, only when no room is left between the neighbours. */
  rebalance: Ranked[]
}

function between(before: number | undefined, after: number | undefined): number | null {
  if (before === undefined && after === undefined) return ORDER_STEP
  if (after === undefined) return (before ?? 0) + ORDER_STEP
  if (before === undefined) return after >= 2 ? Math.floor(after / 2) : null
  return after - before >= 2 ? before + Math.floor((after - before) / 2) : null
}

/**
 * Rank for an item dropped at `index` among `siblings` (the other items of the
 * column, in display order). Only the moved item is written in the common case;
 * when ranks are too tight, or all equal as on legacy data, the column is renumbered.
 */
export function planOrder(siblings: Ranked[], index: number): OrderPlan {
  const at = Math.max(0, Math.min(index, siblings.length))
  // Equal ranks (legacy data) have no stable relative order: normalize them on first move.
  const tied = siblings.some(
    (sibling, position) => position > 0 && sibling.order === siblings[position - 1]!.order,
  )
  const direct = tied ? null : between(siblings[at - 1]?.order, siblings[at]?.order)
  if (direct !== null) return { order: direct, rebalance: [] }

  // No room left: number the final sequence once, the moved item included.
  const rebalance = siblings.map((sibling, position) => ({
    id: sibling.id,
    order: (position < at ? position + 1 : position + 2) * ORDER_STEP,
  }))

  return { order: (at + 1) * ORDER_STEP, rebalance }
}

/** Orders items by rank, keeping the incoming order for equal ranks. */
export const byRank = <T extends { order?: number }>(items: T[]) =>
  items
    .map((item, position) => ({ item, position }))
    .sort((a, b) => (a.item.order ?? 0) - (b.item.order ?? 0) || a.position - b.position)
    .map(({ item }) => item)
