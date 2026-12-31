import { ref } from 'vue'

/** Lignes montées d'emblée dans un groupe, une colonne ou un tableau. */
export const RENDER_PAGE = 100
/** Lignes ajoutées à chaque « Afficher plus ». */
export const RENDER_STEP = 200

export type WindowedRow<T> = { row: T; index: number }

/**
 * Les `limit` premières lignes, plus celles que `pinned` impose plus loin (élément ouvert ou
 * sélectionné, titre en cours d'édition). `index` est le rang dans la liste complète : le
 * glisser-déposer et les repères de dépôt gardent leurs positions.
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

/** Limites de rendu par clé (groupe, colonne) : chacune grandit par « Afficher plus ». */
export function useRenderLimits(page = RENDER_PAGE, step = RENDER_STEP) {
  const limits = ref<Record<string, number>>({})
  const limitOf = (key: string) => limits.value[key] ?? page
  const showMore = (key: string) => {
    limits.value = { ...limits.value, [key]: limitOf(key) + step }
  }

  return { limitOf, showMore }
}
