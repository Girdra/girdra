import { onBeforeUpdate, onUpdated, type Ref } from 'vue'

type Options = {
  /** Tracked elements: by default everything that has `data-dnd-id` (rows and cards). */
  selector?: string
  /** Attribute that identifies an element from one render to the next. */
  idAttribute?: string
  duration?: number
}

/** Beyond this, measuring would cost more than the animation brings. */
const MAX_TRACKED = 400
const MOVE_THRESHOLD = 1
const EASING = 'cubic-bezier(0.22, 1, 0.36, 1)'

const prefersReducedMotion = () => window.matchMedia?.('(prefers-reduced-motion: reduce)').matches

/**
 * Animates the elements of a container that change place between two renders (FLIP technique): a
 * card dropped in another column, a row moved up, rows that make room for the drop marker slide to
 * their new position instead of jumping. An element that appears in a view that already has content
 * fades in; on the first fill nothing moves. Positions are measured right before and right after
 * each update of the calling component: there is no dependency on the template, which can mix
 * `v-for`, context menus and markers.
 */
export function useFlip(container: Ref<HTMLElement | null | undefined>, options: Options = {}) {
  const selector = options.selector ?? '[data-dnd-id]'
  const idAttribute = options.idAttribute ?? 'data-dnd-id'
  const duration = options.duration ?? 200
  let before = new Map<string, DOMRect>()

  const measure = () => {
    const found = new Map<string, DOMRect>()
    const root = container.value
    if (!root) return found
    const elements = root.querySelectorAll<HTMLElement>(selector)
    if (elements.length > MAX_TRACKED) return found
    for (const element of elements) {
      const id = element.getAttribute(idAttribute)
      const rect = element.getBoundingClientRect()
      // A hidden element (folded group) has no position to find again.
      if (id && (rect.width || rect.height)) found.set(id, rect)
    }
    return found
  }

  onBeforeUpdate(() => {
    before = prefersReducedMotion() ? new Map() : measure()
  })

  onUpdated(() => {
    const previous = before
    before = new Map()
    const root = container.value
    if (!root || prefersReducedMotion()) return
    for (const element of root.querySelectorAll<HTMLElement>(selector)) {
      if (typeof element.animate !== 'function') return
      const id = element.getAttribute(idAttribute)
      if (!id) continue
      const from = previous.get(id)
      const rect = element.getBoundingClientRect()
      if (!rect.width && !rect.height) continue
      if (!from) {
        if (previous.size)
          element.animate(
            [
              { opacity: 0, transform: 'translateY(-6px) scale(0.98)' },
              { opacity: 1, transform: 'none' },
            ],
            { duration, easing: EASING },
          )
        continue
      }
      const dx = from.left - rect.left
      const dy = from.top - rect.top
      if (Math.abs(dx) < MOVE_THRESHOLD && Math.abs(dy) < MOVE_THRESHOLD) continue
      element.animate([{ transform: `translate(${dx}px, ${dy}px)` }, { transform: 'none' }], {
        duration,
        easing: EASING,
      })
    }
  })
}
