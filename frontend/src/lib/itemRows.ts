import type { OrganizationItem } from '@/lib/api'
import { itemTitle, type ChildrenMode } from '@/lib/listViews'

/** Une ligne de la vue Liste : l'élément, son retrait et ce qu'il faut savoir de sa hiérarchie. */
export type ItemRow = {
  item: OrganizationItem
  /** Niveau d'affichage : 0 pour une ligne racine. */
  depth: number
  /** Nombre d'enfants dans la liste complète, filtres et recherche ignorés. */
  childCount: number
  /** `true` ouvert, `false` replié, `null` sans commande de repli. */
  expanded: boolean | null
  /** Titre du parent quand la ligne s'affiche loin de lui (lignes séparées, racine seule, orphelin). */
  parentTitle?: string
}

/**
 * Dispose les éléments en lignes selon le mode d'affichage des enfants :
 * `separate` garde l'ordre de la vue, `roots` ne garde que les racines, `grouped` place chaque
 * enfant sous son parent et `tree` y ajoute le repli. Un enfant dont le parent n'est pas affiché
 * (filtre, autre groupe) devient une ligne racine qui nomme son parent.
 */
export function arrangeRows(
  items: OrganizationItem[],
  all: OrganizationItem[],
  mode: ChildrenMode,
  collapsed: ReadonlySet<string> = new Set(),
): ItemRow[] {
  const byId = new Map(all.map((item) => [item.id, item]))
  const childCount = new Map<string, number>()
  for (const item of all)
    if (item.parentId) childCount.set(item.parentId, (childCount.get(item.parentId) ?? 0) + 1)
  const parentTitleOf = (item: OrganizationItem) => {
    const parent = item.parentId ? byId.get(item.parentId) : undefined
    return parent ? itemTitle(parent) : undefined
  }
  const row = (
    item: OrganizationItem,
    depth: number,
    expanded: boolean | null,
    away: boolean,
  ): ItemRow => {
    const parentTitle = away ? parentTitleOf(item) : undefined
    return {
      item,
      depth,
      childCount: childCount.get(item.id) ?? 0,
      expanded,
      ...(parentTitle ? { parentTitle } : {}),
    }
  }

  if (mode === 'roots')
    return items
      .filter((item) => !item.parentId || !byId.has(item.parentId))
      .map((item) => row(item, 0, null, false))
  if (mode === 'separate')
    return items.map((item) => row(item, item.depth ?? 0, null, Boolean(item.parentId)))

  const visible = new Map(items.map((item) => [item.id, item]))
  const children = new Map<string, OrganizationItem[]>()
  const roots: OrganizationItem[] = []
  for (const item of items) {
    if (item.parentId && visible.has(item.parentId)) {
      children.set(item.parentId, [...(children.get(item.parentId) ?? []), item])
    } else roots.push(item)
  }
  const rows: ItemRow[] = []
  const seen = new Set<string>()
  /** Les descendants d'un parent replié sont cachés, pas perdus. */
  const hide = (item: OrganizationItem) => {
    for (const kid of children.get(item.id) ?? []) {
      if (seen.has(kid.id)) continue
      seen.add(kid.id)
      hide(kid)
    }
  }
  const walk = (item: OrganizationItem, depth: number, away: boolean) => {
    if (seen.has(item.id)) return
    seen.add(item.id)
    const kids = children.get(item.id) ?? []
    const open = !collapsed.has(item.id)
    rows.push(row(item, depth, mode === 'tree' && kids.length ? open : null, away))
    if (mode === 'tree' && !open) return hide(item)
    for (const kid of kids) walk(kid, depth + 1, false)
  }
  for (const item of roots) walk(item, 0, Boolean(item.parentId))
  // une boucle dans les données ne doit pas faire disparaître des éléments
  for (const item of items) if (!seen.has(item.id)) walk(item, 0, true)
  return rows
}

/** Éléments dont le statut appartient au groupe fermé. */
export function isClosed(
  item: OrganizationItem,
  statuses: Array<{ name: string; group: string }>,
): boolean {
  const status = statuses.find((entry) => entry.name === item.status)
  return status?.group === 'closed'
}
