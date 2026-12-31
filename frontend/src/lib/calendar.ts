import type { OrganizationItem } from '@/lib/api'
import { itemDueAt, utcDay } from '@/lib/listViews'

export type CalendarDay = { day: string; inMonth: boolean; today: boolean; date: number }

const pad = (value: number) => String(value).padStart(2, '0')
export const dayKey = (year: number, month: number, date: number) =>
  `${year}-${pad(month + 1)}-${pad(date)}`

/** Jour civil UTC d'aujourd'hui : les échéances sont des jours UTC, comme le reste de l'application. */
export const todayKey = (now: Date = new Date()) => now.toISOString().slice(0, 10)

/**
 * Semaines (lundi premier) qui couvrent le mois `month` (0 à 11) de `year`, jours des mois voisins
 * compris pour compléter la première et la dernière semaine.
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

/** Éléments classés par jour d'échéance (AAAA-MM-JJ) ; les éléments sans échéance sont à part. */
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

/** « Aujourd'hui », « Demain » ou la date en toutes lettres. */
export function dayLabel(day: string, today: string = todayKey()): string {
  const diff = Math.round(
    (Date.parse(`${day}T00:00:00Z`) - Date.parse(`${today}T00:00:00Z`)) / 86_400_000,
  )
  if (diff === 0) return 'Aujourd’hui'
  if (diff === 1) return 'Demain'
  if (diff === -1) return 'Hier'
  return new Date(`${day}T00:00:00Z`).toLocaleDateString('fr-FR', {
    weekday: 'long',
    day: 'numeric',
    month: 'long',
    timeZone: 'UTC',
  })
}

export const monthLabel = (year: number, month: number) =>
  new Date(Date.UTC(year, month, 1)).toLocaleDateString('fr-FR', {
    month: 'long',
    year: 'numeric',
    timeZone: 'UTC',
  })
