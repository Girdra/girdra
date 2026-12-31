import { computed, onScopeDispose, shallowRef, watchEffect } from 'vue'

/**
 * Éléments réellement montés par les vues de la liste : les enrichissements par ligne (badges de
 * liens, Pull Requests, pièces jointes) ne sont demandés que pour eux.
 */
export function createRenderedItems() {
  const sources = shallowRef<Record<string, readonly string[]>>({})
  const ids = computed(() => new Set(Object.values(sources.value).flat()))
  const report = (source: string, itemIds: readonly string[]) => {
    sources.value = { ...sources.value, [source]: itemIds }
  }

  return { ids, report }
}

export type ReportRendered = ReturnType<typeof createRenderedItems>['report']

/** Une vue déclare ce qu'elle monte, et le retire en se démontant. */
export function reportRendered(
  report: ReportRendered | undefined,
  source: string,
  itemIds: () => readonly string[],
) {
  if (!report) return
  watchEffect(() => report(source, itemIds()))
  onScopeDispose(() => report(source, []))
}
