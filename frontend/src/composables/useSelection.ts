import { computed, ref } from 'vue'

/**
 * Multiple selection of items by id. A click with Shift selects the whole range between the last
 * clicked item and this one, in the display order given by the caller.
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
  /** Removes from the selection the items that are no longer displayed (archived, filtered). */
  function retain(available: string[]) {
    const keep = new Set(available)
    if (ids.value.some((id) => !keep.has(id))) ids.value = ids.value.filter((id) => keep.has(id))
  }

  return { ids, selected, count, toggle, setAll, clear, retain }
}
