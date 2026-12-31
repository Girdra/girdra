import type { OrganizationItem } from '@/lib/api'

export const safeText = (value: unknown) => (typeof value === 'string' ? value : '')

/** Rend un item lisible même si le serveur a omis des champs : aucune chaîne `undefined` à l'écran. */
export function normalizeItem(item: OrganizationItem): OrganizationItem {
  const { source, ...rest } = item ?? ({} as OrganizationItem)
  return {
    ...rest,
    id: safeText(item?.id),
    listId: safeText(item?.listId),
    title: safeText(item?.title),
    status: safeText(item?.status),
    ...(source && typeof source === 'object'
      ? {
          source: {
            ...source,
            available: source.available === true,
            title: safeText(source.title),
            status: safeText(source.status),
            date: safeText(source.date),
          },
        }
      : {}),
    fields: item?.fields && typeof item.fields === 'object' ? item.fields : {},
  }
}
