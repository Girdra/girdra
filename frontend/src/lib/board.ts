import type { ListStatus, OrganizationItem } from '@/lib/api'
import { itemStatus } from '@/lib/listViews'
import { t } from '@/i18n'
import { compareText } from '@/i18n/format'

export type BoardColumn = {
  /** Status name the column stands for; empty for items without status. */
  key: string
  label: string
  color: string
  group: ListStatus['group'] | 'unknown'
  /** False for a status that no list status defines (legacy free text). */
  defined: boolean
  items: OrganizationItem[]
}

const NO_STATUS_LABEL = t('status.none')

/**
 * Columns of a board: the list statuses in workflow order, then the statuses that only items carry
 * (legacy free text, sorted by name), then “No status” when needed. A projection list defines no
 * statuses: its columns come from its items alone.
 */
export function boardColumns(statuses: ListStatus[], items: OrganizationItem[]): BoardColumn[] {
  const byStatus = new Map<string, OrganizationItem[]>()
  for (const item of items) {
    const key = itemStatus(item)
    byStatus.set(key, [...(byStatus.get(key) ?? []), item])
  }

  const defined = statuses.map<BoardColumn>((status) => ({
    key: status.name,
    label: status.name,
    color: status.color ?? '',
    group: status.group,
    defined: true,
    items: byStatus.get(status.name) ?? [],
  }))
  const known = new Set(statuses.map((status) => status.name))
  const extra = [...byStatus.keys()]
    .filter((key) => key !== '' && !known.has(key))
    .sort((a, b) => compareText(a, b))
    .map<BoardColumn>((key) => ({
      key,
      label: key,
      color: '',
      group: 'unknown',
      defined: false,
      items: byStatus.get(key) ?? [],
    }))
  const without = byStatus.get('')
  return [
    ...defined,
    ...extra,
    ...(without?.length
      ? [
          {
            key: '',
            label: NO_STATUS_LABEL,
            color: '',
            group: 'unknown' as const,
            defined: false,
            items: without,
          },
        ]
      : []),
  ]
}

/** Position of a status in the workflow, for ordering groups; unknown ones go last, empty at the very end. */
export function statusRank(statuses: ListStatus[], name: string): number {
  if (name === '') return Number.MAX_SAFE_INTEGER
  const index = statuses.findIndex((status) => status.name === name)
  return index < 0 ? statuses.length : index
}

/** An item moved into a done status is completed; moved back to an active one it is reopened. */
export function completionFor(
  statuses: ListStatus[],
  name: string,
  now: () => Date = () => new Date(),
): string | null {
  const group = statuses.find((status) => status.name === name)?.group
  if (group === 'done' || group === 'closed') return now().toISOString()
  return null
}

export const STATUS_COLORS: Array<{ name: string; label: string; css: string }> = [
  { name: 'gray', label: t('itemType.color.gray'), css: '#94a3b8' },
  { name: 'blue', label: t('itemType.color.blue'), css: '#3b82f6' },
  { name: 'green', label: t('itemType.color.green'), css: '#22c55e' },
  { name: 'yellow', label: t('itemType.color.yellow'), css: '#eab308' },
  { name: 'orange', label: t('itemType.color.orange'), css: '#f97316' },
  { name: 'red', label: t('itemType.color.red'), css: '#ef4444' },
  { name: 'purple', label: t('itemType.color.purple'), css: '#a855f7' },
  { name: 'pink', label: t('itemType.color.pink'), css: '#ec4899' },
]

/** CSS color of a stored status color: a palette name, a hex value, or nothing. */
export function statusColor(value?: string): string {
  if (!value) return ''
  return (
    STATUS_COLORS.find((color) => color.name === value)?.css ?? (value.startsWith('#') ? value : '')
  )
}
