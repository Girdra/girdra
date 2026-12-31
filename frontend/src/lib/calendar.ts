import type { OrganizationItem } from '@/lib/api'
import { itemDueAt, utcDay } from '@/lib/listViews'
import { t } from '@/i18n'
import { formatDate, formatDay } from '@/i18n/format'

export type CalendarDay = { day: string; inMonth: boolean; today: boolean; date: number }

const pad = (value: number) => String(value).padStart(2, '0')
export const dayKey = (year: number, month: number, date: number) =>
  `${year}-${pad(month + 1)}-${pad(date)}`

/** UTC calendar day of today: due dates are UTC days, like in the rest of the application. */
export const todayKey = (now: Date = new Date()) => now.toISOString().slice(0, 10)

/**
 * Weeks (Monday first) that cover the month `month` (0 to 11) of `year`, including the days of the
 * neighbor months that complete the first and the last week.
 */
export function monthGrid(
  year: number,
  month: number,
  today: string = todayKey(),
): CalendarDay[][] {
  const first = new Date(Date.UTC(year, month, 1))
  const offset = (first.getUTCDay() + 6) % 7
  const start = Date.UTC(year, month, 1 - offset)
  const days = Math.ceil((offset + new Date(Date.UTC(year, month + 1, 0)).getUTCDate()) / 7) * 7
  const weeks: CalendarDay[][] = []
  for (let index = 0; index < days; index++) {
    const date = new Date(start + index * 86_400_000)
    const key = date.toISOString().slice(0, 10)
    const cell = {
      day: key,
      inMonth: date.getUTCMonth() === month,
      today: key === today,
      date: date.getUTCDate(),
    }
    if (index % 7 === 0) weeks.push([cell])
    else weeks[weeks.length - 1]!.push(cell)
  }
  return weeks
}

/** Items by due day (YYYY-MM-DD); items without a due date are kept apart. */
export function itemsByDay(items: OrganizationItem[]): {
  byDay: Map<string, OrganizationItem[]>
  undated: OrganizationItem[]
} {
  const byDay = new Map<string, OrganizationItem[]>()
  const undated: OrganizationItem[] = []
  for (const item of items) {
    const day = utcDay(itemDueAt(item))
    if (!day) undated.push(item)
    else byDay.set(day, [...(byDay.get(day) ?? []), item])
  }
  return { byDay, undated }
}

/** “Today”, “Tomorrow” or the date in full. */
export function dayLabel(day: string, today: string = todayKey()): string {
  const diff = Math.round(
    (Date.parse(`${day}T00:00:00Z`) - Date.parse(`${today}T00:00:00Z`)) / 86_400_000,
  )
  if (diff === 0) return t('date.today')
  if (diff === 1) return t('date.tomorrow')
  if (diff === -1) return t('date.yesterday')
  return formatDay(day, { weekday: 'long', day: 'numeric', month: 'long' })
}

export const monthLabel = (year: number, month: number) =>
  formatDate(Date.UTC(year, month, 1), {
    month: 'long',
    year: 'numeric',
    timeZone: 'UTC',
  })
