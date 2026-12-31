import type { CustomValue, OrganizationField, OrganizationItem } from '@/lib/api'
import { t } from '@/i18n'
import { compareText, formatDay, formatAmount, formatNumber, parseNumber } from '@/i18n/format'

export const FIELD_PREFIX = 'field:'

export const fieldColumn = (id: string) => `${FIELD_PREFIX}${id}`
export const isFieldColumn = (column: string) => column.startsWith(FIELD_PREFIX)
export const fieldIdOf = (column: string) => column.slice(FIELD_PREFIX.length)

/** Types a person can add from a view; multi-select and relations come with their own editors. */
export const FIELD_TYPES: Array<{ type: string; label: string; hint: string }> = [
  { type: 'text', label: t('fieldType.text'), hint: t('fieldType.textHint') },
  { type: 'number', label: t('fieldType.number'), hint: t('fieldType.numberHint') },
  { type: 'amount', label: t('fieldType.amount'), hint: t('fieldType.amountHint') },
  { type: 'date', label: t('fieldType.date'), hint: t('fieldType.dateHint') },
  { type: 'checkbox', label: t('fieldType.checkbox'), hint: t('fieldType.checkboxHint') },
  { type: 'select', label: t('fieldType.select'), hint: t('fieldType.selectHint') },
  { type: 'multi-select', label: t('fieldType.multiSelect'), hint: t('fieldType.multiSelectHint') },
  { type: 'relation', label: t('fieldType.relation'), hint: t('fieldType.relationHint') },
  {
    type: 'pull-request',
    label: 'Pull request',
    hint: t('fieldType.pullRequestHint'),
  },
]

export const fieldTypeLabel = (type: string) =>
  FIELD_TYPES.find((entry) => entry.type === type)?.label ??
  (type === 'tags' ? t('fieldType.tags') : type)

/** Amount columns state their display unit; their stored values remain integer cents. */
export const fieldLabel = (field: Pick<OrganizationField, 'name' | 'type'>) => {
  if (field.type !== 'amount') return field.name
  if (field.name === 'amountCents') return t('fieldType.amountEuros')
  return field.name.includes('€') ? field.name : `${field.name} (€)`
}

export const isEditableField = (field: OrganizationField) =>
  field.type === 'tags' || FIELD_TYPES.some((entry) => entry.type === field.type)

/** Fields still alive, in the order they were set (then creation order). */
export const liveFields = (fields: OrganizationField[]) =>
  fields
    .filter((field) => !field.archivedAt && isEditableField(field))
    .sort((a, b) => (a.order ?? 0) - (b.order ?? 0) || a.id.localeCompare(b.id))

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
      return value.number === undefined
        ? ''
        : formatNumber(value.number, { maximumFractionDigits: 20, useGrouping: false })
    case 'amount':
      return value.amount === undefined ? '' : formatAmount(value.amount)
    case 'date': {
      const iso = day(value.date)
      return iso ? formatDay(iso) : ''
    }
    case 'checkbox':
      return value.checkbox ? t('common.yes') : ''
    case 'select':
      return value.option ?? ''
    case 'multi-select':
      return value.options?.join(', ') ?? ''
    case 'tags':
      return [...(value.options ?? [])].sort(compareText).join(', ')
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
      const number = parseNumber(text)
      return Number.isFinite(number) ? { type: 'number', number } : undefined
    }
    case 'amount': {
      const amount = parseNumber(text)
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
        ? { type: 'tags', options: options.sort(compareText) }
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
