import type { OrganizationItem } from '@/lib/api'
import { t } from '@/i18n'

/** Generic destination of a linked source still in scope. */
export function sourcePath(item: OrganizationItem) {
  const ref = item.sourceRef
  if (!ref || !item.source?.available || item.source.archived) return undefined
  if (ref.domain === 'item')
    return {
      path: '/lists',
      query: {
        ...(item.source.listId ? { listId: item.source.listId } : {}),
        item: item.source.itemId ?? ref.id,
      },
    }
  if (ref.domain === 'follow_up_list') return { path: '/lists', query: { listId: ref.id } }
  return undefined
}

/** Destination of a resolved generic relation. */
export function relationPath(relation: { domain: string; id: string }) {
  if (relation.domain === 'item') return { path: '/lists', query: { item: relation.id } }
  if (relation.domain === 'follow_up_list')
    return { path: '/lists', query: { listId: relation.id } }
  return undefined
}

export function sourceUnavailableLabel(item: OrganizationItem) {
  if (item.source?.archived) return t('item.source.archived')
  if (!item.source?.available) return t('item.source.unavailable')
  return t('item.source.readOnly')
}

export function sourceActionLabel(_item: OrganizationItem) {
  return t('item.source.open')
}

/** Generic message of an empty list. */
export const emptyListMessage = () => t('item.source.empty')
