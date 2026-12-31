import type { OrganizationField, OrganizationItem } from '@/lib/api'
import { fieldDisplay, fieldIdOf, isFieldColumn } from '@/lib/customFields'
import { itemDueAt, itemStatus, itemTitle, itemType } from '@/lib/listViews'

const amountFormatter = new Intl.NumberFormat('fr-FR', {
  style: 'currency',
  currency: 'EUR',
})

function dateDisplay(value?: string): string {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  return new Intl.DateTimeFormat('fr-FR', {
    day: '2-digit',
    month: '2-digit',
    year: 'numeric',
    timeZone: 'UTC',
  }).format(date)
}

function valueForColumn(
  item: OrganizationItem,
  column: string,
  fields: Map<string, OrganizationField>,
): string {
  if (isFieldColumn(column)) {
    const fieldID = fieldIdOf(column)
    return fieldDisplay(item.fields?.[fieldID])
  }

  switch (column) {
    case 'title':
      return itemTitle(item)
    case 'status':
      return itemStatus(item)
    case 'dueAt':
      return dateDisplay(itemDueAt(item))
    case 'type':
      return itemType(item)
    case 'amount':
      return item.source?.amountCents === undefined
        ? ''
        : amountFormatter.format(item.source.amountCents / 100)
    default:
      return fields.has(column) ? fieldDisplay(item.fields?.[column]) : ''
  }
}

/** Quote every cell and neutralize spreadsheet formulas before producing delimited text. */
function csvCell(value: string, numeric = false): string {
  const formulaPrefix = /^[\s]*[=+@]/u.test(value) || (!numeric && /^[\s]*-/u.test(value))
  const safe = formulaPrefix ? `'${value}` : value
  return `"${safe.replaceAll('"', '""')}"`
}

function numericColumn(column: string, fields: Map<string, OrganizationField>): boolean {
  if (column === 'amount') return true

  const fieldID = isFieldColumn(column) ? fieldIdOf(column) : column
  const type = fields.get(fieldID)?.type
  return type === 'amount' || type === 'number'
}

export function buildViewCsv(
  items: OrganizationItem[],
  columns: string[],
  labels: (column: string) => string,
  definitions: OrganizationField[],
): string {
  const fields = new Map(definitions.map((field) => [field.id, field]))
  const rows = [
    columns.map((column) => csvCell(labels(column))),
    ...items.map((item) =>
      columns.map((column) =>
        csvCell(valueForColumn(item, column, fields), numericColumn(column, fields)),
      ),
    ),
  ]
  return `\uFEFF${rows.map((row) => row.join(';')).join('\r\n')}\r\n`
}

export function downloadViewCsv(csv: string, filename: string): void {
  const blob = new Blob([csv], { type: 'text/csv;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const anchor = document.createElement('a')
  anchor.href = url
  anchor.download = filename
  anchor.click()
  URL.revokeObjectURL(url)
}

export function exportFilename(listName: string, viewName: string): string {
  const safe = (value: string) =>
    value
      .normalize('NFKD')
      .replace(/[\u0300-\u036f]/gu, '')
      .replace(/[^a-zA-Z0-9_-]+/gu, '-')
      .replace(/^-+|-+$/gu, '')
      .toLowerCase() || 'girdra'
  return `${safe(listName)}-${safe(viewName)}.csv`
}
