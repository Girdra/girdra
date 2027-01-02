import { t } from '@/i18n'
import type { PublicItem, PublicList, PublicStatus, PublicView } from '@/types/api'

/** A column of a shared view, as the portal shows it. */
export interface PortalColumn {
  field: string
  label: string
}

const CUSTOM = 'field:'

const DEFAULT_FIELDS = ['publicId', 'title', 'status', 'type']

function defaultLabel(field: string): string {
  switch (field) {
    case 'publicId':
      return t('portal.table.id')
    case 'title':
      return t('portal.table.title')
    case 'status':
      return t('portal.table.status')
    case 'type':
      return t('portal.table.type')
    case 'portalVotes':
      return t('portal.table.votes')
    case 'createdAt':
      return t('portal.table.created')
    case 'updatedAt':
      return t('portal.table.updated')
    default:
      return field
  }
}

/** The columns of a table: the ones of the view, else the identifier, title, status and type. */
export function columnsOf(view: PublicView | undefined, list: PublicList, items: PublicItem[]) {
  const fields = view?.columns.length
    ? view.columns
    : [...DEFAULT_FIELDS, ...(list.acceptsRequests ? ['portalVotes'] : [])].map((field) => ({
        field,
        label: undefined,
      }))
  const columns: PortalColumn[] = fields.map((column) => {
    if (column.label) return { field: column.field, label: column.label }
    if (!column.field.startsWith(CUSTOM))
      return { field: column.field, label: defaultLabel(column.field) }
    const id = column.field.slice(CUSTOM.length)
    const name = items.flatMap((item) => item.fields).find((field) => field.id === id)?.name
    return { field: column.field, label: name ?? id }
  })
  // The title is what opens an item: a table always has it.
  return columns.some((column) => column.field === 'title')
    ? columns
    : [{ field: 'title', label: defaultLabel('title') }, ...columns]
}

/** The text of a cell; a value the visitor cannot read is left empty. */
export function cellText(item: PublicItem, field: string): string {
  switch (field) {
    case 'publicId':
      return item.publicId
    case 'title':
      return item.title
    case 'status':
      return item.status.name
    case 'type':
      return item.type
    case 'portalVotes':
      return String(item.votes)
    case 'createdAt':
      return new Date(item.createdAt).toLocaleDateString()
    case 'updatedAt':
      return new Date(item.updatedAt).toLocaleDateString()
    default:
      return item.fields.find((entry) => field === CUSTOM + entry.id)?.value ?? ''
  }
}

export interface BoardColumn {
  status: PublicStatus
  items: PublicItem[]
}

/** The columns of a board: one per published status, in the order of the list. */
export function boardColumns(list: PublicList, items: PublicItem[], showEmpty: boolean) {
  const columns = list.statuses.map((status) => ({
    status,
    items: items.filter((item) => item.status.id === status.id),
  }))
  return columns.filter((column) => showEmpty || column.items.length > 0)
}
