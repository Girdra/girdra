import { computed, ref } from 'vue'

/**
 * Sélection multiple d'éléments par identifiant. Un clic avec Maj sélectionne toute la plage entre
 * le dernier élément cliqué et celui-ci, dans l'ordre d'affichage fourni par l'appelant.
 */
export function useSelection() {
  const ids = ref<string[]>([])
  let anchor = ''
  const selected = computed(() => new Set(ids.value))
  const count = computed(() => ids.value.length)

  function toggle(id: string, order: string[] = [], range = false) {
    if (range && anchor && order.includes(anchor) && order.includes(id)) {
      const from = order.indexOf(anchor)
      const to = order.indexOf(id)
      const span = order.slice(Math.min(from, to), Math.max(from, to) + 1)
      ids.value = [...new Set([...ids.value, ...span])]
    } else {
      ids.value = ids.value.includes(id)
        ? ids.value.filter((entry) => entry !== id)
        : [...ids.value, id]
    }
    anchor = id
  }
  function setAll(order: string[]) {
    ids.value = [...order]
  }
  function clear() {
    ids.value = []
    anchor = ''
  }
  /** Retire de la sélection les éléments qui ne sont plus affichés (archivés, filtrés). */
  function retain(available: string[]) {
    const keep = new Set(available)
    if (ids.value.some((id) => !keep.has(id))) ids.value = ids.value.filter((id) => keep.has(id))
  }

  return { ids, selected, count, toggle, setAll, clear, retain }
}
