/**
 * Intention d'un dépôt sur une ligne : repositionner avant ou après, ou devenir enfant.
 *
 * Références : le hitbox `tree-item` d'Atlassian Pragmatic drag and drop découpe une
 * ligne en ¼ haut (avant), ½ milieu (enfant) et ¼ bas (après). Girdra réduit la zone « enfant »
 * pour qu'un dépôt « à peu près en dessous » ne crée jamais de lien : les bords occupent 30 %
 * de la hauteur chacun, et la zone centrale reste d'au moins `MIN_CHILD_PX` pour rester
 * atteignable (Fitts ; WCAG 2.5.8 recommande des cibles d'au moins 24 px, la hauteur d'une ligne
 * étant bornée par la mise en page). Le lien reste aussi accessible sans glisser (menu de la ligne).
 */
export type DropIntent = 'before' | 'child' | 'after'

/** Part de la hauteur de la ligne consacrée à chaque bord de repositionnement. */
export const EDGE_RATIO = 0.3
/** Hauteur minimale de la zone « enfant », en pixels CSS. */
export const MIN_CHILD_PX = 14

export function dropIntent(offsetY: number, height: number, canNest = true): DropIntent {
  if (height <= 0) return offsetY < 0 ? 'before' : 'after'
  const half = height / 2
  if (!canNest) return offsetY < half ? 'before' : 'after'
  const edge = Math.max(0, Math.min(height * EDGE_RATIO, (height - MIN_CHILD_PX) / 2))
  if (offsetY < edge) return 'before'
  if (offsetY > height - edge) return 'after'
  return 'child'
}
