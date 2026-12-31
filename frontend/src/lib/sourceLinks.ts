import type { OrganizationItem } from '@/lib/api'

/** Destination générique d’une source liée encore en scope. */
export function sourcePath(item: OrganizationItem) {
  const ref = item.sourceRef
  if (!ref || !item.source?.available || item.source.archived) return undefined
  if (ref.domain === 'item')
    return {
      path: '/listes',
      query: {
        ...(item.source.listId ? { listId: item.source.listId } : {}),
        item: item.source.itemId ?? ref.id,
      },
    }
  if (ref.domain === 'follow_up_list') return { path: '/listes', query: { listId: ref.id } }
  return undefined
}

/** Destination d’une relation générique résolue. */
export function relationPath(relation: { domain: string; id: string }) {
  if (relation.domain === 'item') return { path: '/listes', query: { item: relation.id } }
  if (relation.domain === 'follow_up_list')
    return { path: '/listes', query: { listId: relation.id } }
  return undefined
}

export function sourceUnavailableLabel(item: OrganizationItem) {
  if (item.source?.archived) return 'Source archivée'
  if (!item.source?.available) return 'Source indisponible'
  return 'Source liée disponible en lecture seule.'
}

export function sourceActionLabel(_item: OrganizationItem) {
  return 'Ouvrir l’élément lié'
}

/** Message générique d’une liste vide. */
export const emptyListMessage = () => 'Aucun élément.'
