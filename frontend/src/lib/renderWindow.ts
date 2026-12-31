import { ref } from 'vue'

/** Rows mounted right away in a group, a column or a table. */
export const RENDER_PAGE = 100
/** Rows added by each “Show more”. */
export const RENDER_STEP = 200

export type WindowedRow<T> = { row: T; index: number }

/**
 * The first `limit` rows, plus those that `pinned` requires further down (open or selected item,
 * title being edited). `index` is the rank in the full list: drag and drop and the drop markers
 * keep their positions.
 */
export function renderWindow<T>(
  rows: readonly T[],
  limit: number,
  pinned?: (row: T) => boolean,
): WindowedRow<T>[] {
  const shown: WindowedRow<T>[] = []
  rows.forEach((row, index) => {
    if (index < limit || pinned?.(row)) shown.push({ row, index })
  })

  return shown
}

/** Render limits by key (group, column): each one grows with “Show more”. */
export function useRenderLimits(page = RENDER_PAGE, step = RENDER_STEP) {
  const limits = ref<Record<string, number>>({})
  const limitOf = (key: string) => limits.value[key] ?? page
  const showMore = (key: string) => {
    limits.value = { ...limits.value, [key]: limitOf(key) + step }
  }

  return { limitOf, showMore }
}
