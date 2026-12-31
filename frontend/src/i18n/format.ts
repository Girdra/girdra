import { formatLocale, t } from '@/i18n'

/** Dates, numbers and sorting in the active language. Pass `timeZone: 'UTC'` for calendar days. */
export function formatDate(
  value: string | number | Date,
  options: Intl.DateTimeFormatOptions = { dateStyle: 'medium' },
): string {
  return new Intl.DateTimeFormat(formatLocale(), options).format(new Date(value))
}

/** A calendar day `YYYY-MM-DD`, without any time zone shift. */
export const formatDay = (
  day: string,
  options: Intl.DateTimeFormatOptions = { dateStyle: 'medium' },
): string => formatDate(`${day}T00:00:00Z`, { ...options, timeZone: 'UTC' })

const SHORT_DATE: Intl.DateTimeFormatOptions = { day: '2-digit', month: '2-digit', year: 'numeric' }

/** Numeric form of a day, as a person types it: `12/31/2026` or `31/12/2026` depending on the locale. */
export const formatShortDate = (value: Date): string => formatDate(value, SHORT_DATE)

/** Hint for a typed day, in the order of the locale: `mm/dd/yyyy`. */
export const shortDatePlaceholder = (): string => {
  const names: Record<string, string> = {
    day: t('date.placeholder.day'),
    month: t('date.placeholder.month'),
    year: t('date.placeholder.year'),
  }
  return new Intl.DateTimeFormat(formatLocale(), SHORT_DATE)
    .formatToParts()
    .map(({ type, value }) => names[type] ?? value)
    .join('')
}

/** Reads a typed day in the order of the locale. The year is optional; `2026-12-31` always works. */
export function parseShortDate(text: string, now = new Date()): Date | undefined {
  const typed = text
    .trim()
    .split(/[/.\-\s]+/)
    .filter(Boolean)
  if (!typed.every((part) => /^\d+$/.test(part))) return undefined
  const order = /^\d{4}-/.test(text.trim())
    ? ['year', 'month', 'day']
    : new Intl.DateTimeFormat(formatLocale(), SHORT_DATE)
        .formatToParts(now)
        .map((part) => part.type as string)
        .filter((type) => ['day', 'month', 'year'].includes(type))
  const names = typed.length === 2 ? order.filter((name) => name !== 'year') : order
  if (typed.length !== names.length) return undefined
  const part = (name: string) => Number(typed[names.indexOf(name)])
  const [year, month, day] = [
    names.includes('year') ? part('year') : now.getFullYear(),
    part('month'),
    part('day'),
  ]
  const date = new Date(year, month - 1, day)
  const valid = date.getFullYear() === year && date.getMonth() === month - 1
  return valid && date.getDate() === day ? date : undefined
}

/** Names of the days, Sunday first like `Date.getDay()`. */
export const weekdayNames = (weekday: 'long' | 'short' | 'narrow'): string[] =>
  Array.from({ length: 7 }, (_, day) => formatDay(`2023-01-0${day + 1}`, { weekday }))

export const monthNames = (): string[] =>
  Array.from({ length: 12 }, (_, month) =>
    formatDate(Date.UTC(2023, month), { month: 'long', timeZone: 'UTC' }),
  )

export const formatNumber = (value: number | bigint, options?: Intl.NumberFormatOptions): string =>
  new Intl.NumberFormat(formatLocale(), options).format(value)

/** Amount stored in cents, with its currency. */
export const formatAmount = (cents: number | bigint, currency = 'EUR'): string => {
  // A decimal string keeps every digit of a large amount; the type of `format` does not know it yet.
  const exact = `${cents}E-2` as unknown as number
  return new Intl.NumberFormat(formatLocale(), { style: 'currency', currency }).format(exact)
}

/** `0.42` as `42%`. */
export const formatPercent = (ratio: number): string => formatNumber(ratio, { style: 'percent' })

/**
 * Reads a typed number, `NaN` when it is not one. The thousands separator of the locale is accepted
 * (`1,234.5` in English); a comma is otherwise a decimal separator, as on many keyboards.
 */
export function parseNumber(text: string): number {
  const compact = text.replace(/\s/g, '')
  const decimal = new Intl.NumberFormat(formatLocale())
    .formatToParts(0.5)
    .find((part) => part.type === 'decimal')?.value
  if (decimal === '.' && /^-?\d{1,3}(,\d{3})+(\.\d+)?$/.test(compact))
    return Number(compact.replaceAll(',', ''))
  return Number(compact.replace(',', '.'))
}

export const formatRelative = (
  value: number,
  unit: Intl.RelativeTimeFormatUnit,
  style: Intl.RelativeTimeFormatStyle = 'long',
): string =>
  new Intl.RelativeTimeFormat(formatLocale(), { numeric: 'auto', style }).format(value, unit)

/** `Monday, Tuesday and Friday`. */
export const formatList = (values: string[]): string =>
  new Intl.ListFormat(formatLocale(), { type: 'conjunction' }).format(values)

/** `Monday, Tuesday or Friday`. */
export const formatChoice = (values: string[]): string =>
  new Intl.ListFormat(formatLocale(), { type: 'disjunction' }).format(values)

let collator: { locale: string; compare: (a: string, b: string) => number } | undefined

/** Order of two names in the active language. */
export function compareText(a: string, b: string): number {
  const locale = formatLocale()
  if (collator?.locale !== locale) collator = { locale, compare: new Intl.Collator(locale).compare }
  return collator.compare(a, b)
}
