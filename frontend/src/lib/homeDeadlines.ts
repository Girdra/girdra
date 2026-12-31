import { dueAtFromInputValue, dueAtInputValue } from './itemDueAt'
import { formatDate } from '@/i18n/format'

export type HomeDeadlineBucket = 'overdue' | 'today' | 'week' | 'later'

function dateInTimeZone(value: Date, timeZone: string): string {
  if (Number.isNaN(value.getTime())) return ''

  const parts = new Intl.DateTimeFormat('en-CA', {
    timeZone,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  }).formatToParts(value)
  const values = Object.fromEntries(parts.map(({ type, value }) => [type, value]))
  return `${values.year}-${values.month}-${values.day}`
}

function addCalendarDays(day: string, days: number): string {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(day)
  if (!match || !Number.isInteger(days)) return ''

  const date = new Date(Date.UTC(Number(match[1]), Number(match[2]) - 1, Number(match[3]) + days))
  return date.toISOString().slice(0, 10)
}

function localDeadlineDay(value: string, timeZone: string): string {
  const day = dueAtInputValue(value, timeZone).slice(0, 10)
  return /^\d{4}-\d{2}-\d{2}$/.test(day) ? day : ''
}

export function homeDeadlineBucket(
  dueAt: string,
  now = new Date(),
  timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone,
): HomeDeadlineBucket {
  const dueDay = localDeadlineDay(dueAt, timeZone)
  const today = dateInTimeZone(now, timeZone)
  if (!dueDay || !today) return 'later'

  const tomorrow = addCalendarDays(today, 1)
  const weekday = new Date(`${today}T00:00:00.000Z`).getUTCDay()
  const daysUntilNextMonday = 7 - ((weekday + 6) % 7)
  const weekEnd = addCalendarDays(today, daysUntilNextMonday)

  if (dueDay < today) return 'overdue'
  if (dueDay < tomorrow) return 'today'
  if (dueDay < weekEnd) return 'week'
  return 'later'
}

export function postponeHomeDeadline(
  dueAt: string,
  days: number,
  timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone,
): string | null {
  const localValue = dueAtInputValue(dueAt, timeZone)
  if (!localValue) return null

  const targetDay = addCalendarDays(localValue.slice(0, 10), days)
  const localTime = localValue.slice(11, 16)
  if (!targetDay || !localTime) return null

  const shifted = dueAtFromInputValue(`${targetDay}T${localTime}`, timeZone)
  return typeof shifted === 'string' ? new Date(shifted).toISOString() : null
}

export function formatHomeDeadlineDate(
  dueAt?: string,
  timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone,
): string {
  if (!dueAt) return ''
  const day = localDeadlineDay(dueAt, timeZone)
  if (!day) return ''

  return formatDate(`${day}T00:00:00.000Z`, {
    dateStyle: 'medium',
    timeZone: 'UTC',
  })
}
