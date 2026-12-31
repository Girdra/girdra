import type { CustomValue, OrganizationField, OrganizationItem } from '@/lib/api'

export const FIELD_PREFIX = 'field:'

export const fieldColumn = (id: string) => `${FIELD_PREFIX}${id}`
export const isFieldColumn = (column: string) => column.startsWith(FIELD_PREFIX)
export const fieldIdOf = (column: string) => column.slice(FIELD_PREFIX.length)

/** Types a person can add from a view; multi-select and relations come with their own editors. */
export const FIELD_TYPES: Array<{ type: string; label: string; hint: string }> = [
  { type: 'text', label: 'Texte', hint: 'Une note courte, un nom, une référence.' },
  { type: 'number', label: 'Nombre', hint: 'Une quantité, une surface, une note.' },
  { type: 'amount', label: 'Montant', hint: 'Un montant en euros.' },
  { type: 'date', label: 'Date', hint: 'Un jour précis.' },
  { type: 'checkbox', label: 'Case à cocher', hint: 'Oui ou non.' },
  { type: 'select', label: 'Choix', hint: 'Une valeur parmi une liste.' },
  { type: 'multi-select', label: 'Choix multiples', hint: 'Plusieurs valeurs parmi une liste.' },
  { type: 'relation', label: 'Relation', hint: 'Lier un autre élément.' },
  {
    type: 'pull-request',
    label: 'Pull request',
    hint: 'Référence optionnelle vers une Pull Request GitHub.',
  },
]

export const fieldTypeLabel = (type: string) =>
  FIELD_TYPES.find((entry) => entry.type === type)?.label ?? (type === 'tags' ? 'Tags' : type)

/** Amount columns state their display unit; their stored values remain integer cents. */
export const fieldLabel = (field: Pick<OrganizationField, 'name' | 'type'>) => {
  if (field.type !== 'amount') return field.name
  if (field.name === 'amountCents') return 'Montant (€)'
  return field.name.includes('€') ? field.name : `${field.name} (€)`
}

export const isEditableField = (field: OrganizationField) =>
  field.type === 'tags' || FIELD_TYPES.some((entry) => entry.type === field.type)

/** Fields still alive, in the order they were set (then creation order). */
export const liveFields = (fields: OrganizationField[]) =>
  fields
    .filter((field) => !field.archivedAt && isEditableField(field))
    .sort((a, b) => (a.order ?? 0) - (b.order ?? 0) || a.id.localeCompare(b.id))

const euros = new Intl.NumberFormat('fr-FR', { style: 'currency', currency: 'EUR' })

const day = (value?: string) => {
  const parsed = value ? new Date(value) : undefined
  return parsed && !Number.isNaN(parsed.getTime()) ? parsed.toISOString().slice(0, 10) : ''
}

/** Text shown for a value; empty when the item has none. */
export function fieldDisplay(value: CustomValue | undefined): string {
  if (!value) return ''
  switch (value.type) {
    case 'text':
    case 'pull-request':
      return value.text ?? ''
    case 'number':
      return value.number === undefined ? '' : String(value.number).replace('.', ',')
    case 'amount':
      return value.amount === undefined ? '' : euros.format(value.amount / 100)
    case 'date': {
      const iso = day(value.date)
      return iso
        ? new Date(`${iso}T00:00:00Z`).toLocaleDateString('fr-FR', { timeZone: 'UTC' })
        : ''
    }
    case 'checkbox':
      return value.checkbox ? 'Oui' : ''
    case 'select':
      return value.option ?? ''
    case 'multi-select':
      return value.options?.join(', ') ?? ''
    case 'tags':
      return [...(value.options ?? [])].sort((a, b) => a.localeCompare(b, 'fr')).join(', ')
    case 'relation':
      return value.relation?.label ?? value.option ?? value.relation?.id ?? ''
    default:
      return ''
  }
}

/** Value to put in an input to edit the field. */
export function fieldDraft(value: CustomValue | undefined): string {
  if (!value) return ''
  switch (value.type) {
    case 'number':
      return value.number === undefined ? '' : String(value.number)
    case 'amount':
      return value.amount === undefined ? '' : (value.amount / 100).toFixed(2)
    case 'date':
      return day(value.date)
    case 'text':
    case 'pull-request':
      return value.text ?? ''
    case 'select':
      return value.option ?? ''
    case 'multi-select':
    case 'tags':
      return value.options?.join('\n') ?? ''
    case 'relation':
      return value.option ?? ''
    default:
      return ''
  }
}

/**
 * Value to save from what was typed, `null` to clear it, `undefined` when the input
 * cannot be understood (the caller keeps the old value and tells the person).
 */
export function fieldValueFrom(
  field: Pick<OrganizationField, 'type' | 'options'>,
  raw: string | boolean,
): CustomValue | null | undefined {
  if (field.type === 'checkbox') return raw === true ? { type: 'checkbox', checkbox: true } : null
  const text = String(raw).trim()
  if (!text) return null
  switch (field.type) {
    case 'text':
      return { type: 'text', text }
    case 'pull-request':
      return { type: 'pull-request', text }
    case 'number': {
      const number = Number(text.replace(',', '.'))
      return Number.isFinite(number) ? { type: 'number', number } : undefined
    }
    case 'amount': {
      const amount = Number(text.replace(/\s/g, '').replace(',', '.'))
      return Number.isFinite(amount)
        ? { type: 'amount', amount: Math.round(amount * 100) }
        : undefined
    }
    case 'date':
      return /^\d{4}-\d{2}-\d{2}$/.test(text)
        ? { type: 'date', date: `${text}T00:00:00Z` }
        : undefined
    case 'select':
      return (field.options ?? []).includes(text) ? { type: 'select', option: text } : undefined
    case 'relation':
      return { type: 'relation', option: text }
    case 'multi-select': {
      const options = text.split('\n').filter(Boolean)
      return options.every((option) => (field.options ?? []).includes(option))
        ? { type: 'multi-select', options }
        : undefined
    }
    case 'tags': {
      const options = [
        ...new Set(
          text
            .split('\n')
            .map((tag) => tag.trim())
            .filter(Boolean),
        ),
      ]
      return options.every((tag) => (field.options ?? []).includes(tag))
        ? { type: 'tags', options: options.sort((a, b) => a.localeCompare(b, 'fr')) }
        : undefined
    }
    default:
      return undefined
  }
}

/** Sortable form of an item's value: numbers and ISO days compare naturally, text by locale. */
export function fieldSortValue(item: OrganizationItem, id: string): string | number {
  const value = item.fields?.[id]
  if (!value) return ''
  switch (value.type) {
    case 'number':
      return value.number ?? ''
    case 'amount':
      return value.amount ?? ''
    case 'date':
      return day(value.date)
    case 'checkbox':
      return value.checkbox ? 1 : ''
    default:
      return fieldDisplay(value)
  }
}
