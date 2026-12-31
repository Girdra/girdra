import { computed, onScopeDispose, shallowRef, watchEffect } from 'vue'

/**
 * Items really mounted by the views of the list: the additions per row (link badges, pull requests,
 * attachments) are only requested for them.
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

/** A view declares what it mounts, and withdraws it when it unmounts. */
export function reportRendered(
  report: ReportRendered | undefined,
  source: string,
  itemIds: () => readonly string[],
) {
  if (!report) return
  watchEffect(() => report(source, itemIds()))
  onScopeDispose(() => report(source, []))
}
