import type { OrganizationItem } from '@/lib/api'

/** Identifiants de tous les descendants d'un item (enfants, petits-enfants…). */
export function descendantIds(items: OrganizationItem[], id: string): Set<string> {
  const children = new Map<string, string[]>()
  for (const item of items) {
    if (!item.parentId) continue
    children.set(item.parentId, [...(children.get(item.parentId) ?? []), item.id])
  }
  const found = new Set<string>()
  const queue = [...(children.get(id) ?? [])]
  while (queue.length) {
    const next = queue.shift()!
    if (found.has(next)) continue
    found.add(next)
    queue.push(...(children.get(next) ?? []))
  }
  return found
}

/**
 * Items qui peuvent devenir le parent de `item` : ceux de sa liste, hors lui-même et ses
 * descendants (le serveur refuse les cycles), dans l'ordre de la liste.
 */
export function parentCandidates(
  items: OrganizationItem[],
  item: OrganizationItem,
): OrganizationItem[] {
  const excluded = descendantIds(items, item.id)
  return items.filter(
    (entry) => entry.listId === item.listId && entry.id !== item.id && !excluded.has(entry.id),
  )
}

/** Frères d'un item (même liste, même parent, même statut) dans l'ordre de la liste. */
export function siblingsOf(items: OrganizationItem[], item: OrganizationItem): OrganizationItem[] {
  return items
    .filter(
      (entry) =>
        entry.listId === item.listId &&
        (entry.parentId ?? '') === (item.parentId ?? '') &&
        entry.status === item.status,
    )
    .sort((a, b) => a.order - b.order)
}

/** Peut-on monter ou descendre `item` parmi ses frères ? */
export function siblingPosition(items: OrganizationItem[], item: OrganizationItem) {
  const siblings = siblingsOf(items, item)
  const index = siblings.findIndex((entry) => entry.id === item.id)
  return { canUp: index > 0, canDown: index >= 0 && index < siblings.length - 1 }
}

/** Chaîne de parents d'un item, du plus proche à la racine (s'arrête sur un cycle). */
export function ancestorsOf(items: OrganizationItem[], item: OrganizationItem): OrganizationItem[] {
  const byId = new Map(items.map((entry) => [entry.id, entry]))
  const chain: OrganizationItem[] = []
  const seen = new Set([item.id])
  let parent = item.parentId ? byId.get(item.parentId) : undefined
  while (parent && !seen.has(parent.id)) {
    chain.push(parent)
    seen.add(parent.id)
    parent = parent.parentId ? byId.get(parent.parentId) : undefined
  }
  return chain
}

export type ParentChoice = {
  item: OrganizationItem
  /** Niveau de l'item dans l'arbre, pour l'indentation. */
  level: number
  /** Raison pour laquelle cet item ne peut pas devenir le parent, sinon `undefined`. */
  reason?: string
}

/**
 * Tous les items de la liste, dans l'ordre de l'arbre, avec la raison qui interdit un choix :
 * l'item lui-même, ses descendants (cycle) ou une source métier non modifiable.
 */
export function parentChoices(items: OrganizationItem[], item: OrganizationItem): ParentChoice[] {
  const descendants = descendantIds(items, item.id)
  const inList = items.filter((entry) => entry.listId === item.listId)
  const ids = new Set(inList.map((entry) => entry.id))
  const children = new Map<string, OrganizationItem[]>()
  const roots: OrganizationItem[] = []
  for (const entry of inList) {
    if (entry.parentId && ids.has(entry.parentId)) {
      children.set(entry.parentId, [...(children.get(entry.parentId) ?? []), entry])
    } else roots.push(entry)
  }
  const out: ParentChoice[] = []
  const visited = new Set<string>()
  const walk = (entry: OrganizationItem, level: number) => {
    if (visited.has(entry.id)) return
    visited.add(entry.id)
    const reason =
      entry.id === item.id
        ? 'C’est cet élément.'
        : descendants.has(entry.id)
          ? 'Sous-élément de cet élément : créerait un cycle.'
          : undefined
    out.push({ item: entry, level, ...(reason ? { reason } : {}) })
    for (const child of children.get(entry.id) ?? []) walk(child, level + 1)
  }
  for (const root of roots) walk(root, 0)
  return out
}
