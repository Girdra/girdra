import { ref } from 'vue'
import type { PaletteItem } from '@/lib/palette'
import { api, type OrganizationList } from '@/lib/api'
import { itemTitle } from '@/lib/listViews'
import { itemParam } from '@/lib/locations'

const CACHE_MS = 60_000

/**
 * Index of the items of all lists for the palette: loaded on opening, kept for one minute. A list
 * that fails is ignored, the others can still be searched.
 */
export function useItemIndex(open: (to: string) => void) {
  const items = ref<PaletteItem[]>([])
  const loading = ref(false)
  let loadedAt = 0

  async function ensure(lists: OrganizationList[]) {
    if (loading.value || Date.now() - loadedAt < CACHE_MS) return
    loading.value = true
    try {
      const results = await Promise.allSettled(
        lists.map(async (list) =>
          ((await api.listOrganizationItems(list.id, false, { summary: true })) ?? [])
            .filter(Boolean)
            .map((item) => {
              // Historical address: the route rewrites it as a readable address (`/spaces/…`).
              const to = `/lists?listId=${list.id}&item=${encodeURIComponent(itemParam(item))}`
              return { label: itemTitle(item), description: list.name, to, action: () => open(to) }
            }),
        ),
      )
      items.value = results.flatMap((result) => (result.status === 'fulfilled' ? result.value : []))
      loadedAt = Date.now()
    } finally {
      loading.value = false
    }
  }

  /** Forgets the cache: to call when an item is created or changed. */
  function invalidate() {
    loadedAt = 0
  }

  return { items, loading, ensure, invalidate }
}
