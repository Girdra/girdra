import { ref } from 'vue'
import type { PaletteItem } from '@/lib/palette'
import { api, type OrganizationList } from '@/lib/api'
import { itemTitle } from '@/lib/listViews'
import { itemParam } from '@/lib/locations'

const CACHE_MS = 60_000

/**
 * Index des éléments de toutes les listes pour la palette : chargé à l'ouverture, gardé une minute.
 * Une liste qui échoue est ignorée, les autres restent cherchables.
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
              // Adresse historique : la route la réécrit en adresse lisible (`/espaces/…`).
              const to = `/listes?listId=${list.id}&item=${encodeURIComponent(itemParam(item))}`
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

  /** Oublie le cache : à appeler quand un élément est créé ou modifié. */
  function invalidate() {
    loadedAt = 0
  }

  return { items, loading, ensure, invalidate }
}
