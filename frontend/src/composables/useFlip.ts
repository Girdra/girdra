import { onBeforeUpdate, onUpdated, type Ref } from 'vue'

type Options = {
  /** Éléments suivis : par défaut tout ce qui porte `data-dnd-id` (lignes et cartes). */
  selector?: string
  /** Attribut qui identifie un élément d'un rendu à l'autre. */
  idAttribute?: string
  duration?: number
}

/** Au-delà, mesurer coûterait plus que l'animation n'apporte. */
const MAX_TRACKED = 400
const MOVE_THRESHOLD = 1
const EASING = 'cubic-bezier(0.22, 1, 0.36, 1)'

const prefersReducedMotion = () => window.matchMedia?.('(prefers-reduced-motion: reduce)').matches

/**
 * Anime les éléments d'un conteneur qui changent de place entre deux rendus (technique FLIP) :
 * une carte déposée dans une autre colonne, une ligne remontée, des lignes qui s'écartent devant
 * le repère de dépôt glissent vers leur nouvelle position au lieu de sauter. Un élément qui
 * apparaît dans une vue déjà remplie entre en fondu ; au premier remplissage rien ne bouge.
 *
 * Les positions sont mesurées juste avant et juste après chaque mise à jour du composant qui
 * l'appelle : aucune dépendance au gabarit, qui peut mêler `v-for`, menus contextuels et repères.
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
      // Un élément masqué (groupe replié) n'a pas de position à retrouver.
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
