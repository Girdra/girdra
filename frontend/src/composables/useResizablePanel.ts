import { computed, onMounted, onScopeDispose, ref, watch } from 'vue'

/** Largeur préférée en pixels ; les limites d’écran ne modifient pas la préférence. */
export function useResizablePanel(storageKey: () => string | undefined) {
  const preferred = ref(896)
  const viewport = ref(typeof window === 'undefined' ? 1200 : window.innerWidth)
  const min = computed(() => Math.min(320, Math.max(0, viewport.value - 240)))
  const max = computed(() => Math.max(min.value, Math.min(1600, viewport.value - 240)))
  const width = computed(() => Math.min(max.value, Math.max(min.value, preferred.value)))
  let drag: { pointerId: number; x: number; width: number } | undefined

  function resizeViewport() {
    viewport.value = window.innerWidth
  }
  onMounted(() => {
    watch(
      storageKey,
      (key) => {
        preferred.value = 896
        if (!key) return
        try {
          const saved = Number(localStorage.getItem(key))
          if (Number.isFinite(saved) && saved >= 320 && saved <= 1600) preferred.value = saved
        } catch {
          // Stockage indisponible : conserver la largeur par défaut.
        }
      },
      { immediate: true },
    )
    window.addEventListener('resize', resizeViewport)
  })
  onScopeDispose(() => window.removeEventListener('resize', resizeViewport))

  function setWidth(value: number) {
    preferred.value = Math.min(max.value, Math.max(min.value, value))
  }
  function persist() {
    const key = storageKey()
    if (key) {
      try {
        localStorage.setItem(key, String(preferred.value))
      } catch {
        /* Stockage indisponible. */
      }
    }
  }
  function start(event: PointerEvent) {
    if (event.button !== 0) return
    event.preventDefault()
    const handle = event.currentTarget as HTMLElement
    handle.setPointerCapture(event.pointerId)
    drag = { pointerId: event.pointerId, x: event.clientX, width: width.value }
  }
  function move(event: PointerEvent) {
    if (drag?.pointerId === event.pointerId) setWidth(drag.width + drag.x - event.clientX)
  }
  function end(event: PointerEvent) {
    if (drag?.pointerId !== event.pointerId) return
    drag = undefined
    persist()
  }
  function keydown(event: KeyboardEvent) {
    const step = event.shiftKey ? 80 : 32
    const values: Record<string, number> = {
      ArrowLeft: width.value + step,
      ArrowRight: width.value - step,
      Home: min.value,
      End: max.value,
    }
    const value = values[event.key]
    if (value === undefined) return
    event.preventDefault()
    setWidth(value)
    persist()
  }
  return { width, min, max, start, move, end, keydown }
}
