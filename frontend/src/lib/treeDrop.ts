import { dropIntent } from '@/lib/dropIntent'

/**
 * Intention d'un dépôt dans l'arborescence Espace → Dossier → Liste.
 *
 * Même logique que la vue Liste (`dropIntent`) : un dépôt est « avant », « après » ou « dedans ».
 * - un élément du même type que la ligne visée (liste sur liste, dossier sur dossier, espace sur
 *   espace) se place avant ou après : moitié haute / moitié basse, il n'y a pas de zone « dedans » ;
 * - un élément qui peut être rangé dans la ligne visée (liste sur dossier ou espace, dossier sur
 *   espace) y entre sur toute la hauteur de la ligne : les lignes d'un arbre sont basses (≈ 28 px),
 *   une zone centrale ne laisserait pas de cible atteignable ;
 * - tout le reste est refusé (`null`) : le navigateur n'affiche pas de dépôt possible.
 */
export type TreeKind = 'space' | 'folder' | 'list'
export type TreeDrop = 'before' | 'after' | 'inside'

/** Ce qu'une ligne d'un type donné peut contenir. */
const CONTAINS: Record<TreeKind, TreeKind[]> = {
  space: ['folder', 'list'],
  folder: ['list'],
  list: [],
}

export function treeDropIntent(
  source: TreeKind,
  target: TreeKind,
  offsetY: number,
  height: number,
): TreeDrop | null {
  if (source === target) {
    // Sans mesure (aucune mise en page), on garde l'ancien comportement : placer avant la cible.
    if (height <= 0) return 'before'
    return dropIntent(offsetY, height, false) === 'before' ? 'before' : 'after'
  }
  return CONTAINS[target].includes(source) ? 'inside' : null
}

/**
 * Indice final de l'élément déplacé parmi ses frères (déjà ordonnés, lui compris) pour qu'il tombe
 * avant ou après la cible. `null` quand rien ne change.
 */
export function finalIndex(from: number, to: number, position: 'before' | 'after'): number | null {
  if (from < 0 || to < 0 || from === to) return null
  let index = position === 'after' ? to + 1 : to
  if (from < index) index -= 1
  return index === from ? null : index
}
