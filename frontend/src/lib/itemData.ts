import type { OrganizationItem } from '@/lib/api'

export const safeText = (value: unknown) => (typeof value === 'string' ? value : '')

/**
 * Makes an item readable even if the server left out fields: no `undefined` string on the screen.
 */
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
