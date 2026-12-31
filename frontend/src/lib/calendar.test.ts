import { describe, expect, it } from 'vitest'
import type { OrganizationItem } from '@/lib/api'
import { dayKey, dayLabel, itemsByDay, monthGrid, monthLabel } from './calendar'

const item = (id: string, dueAt?: string): OrganizationItem => ({
  id,
  listId: 'l',
  type: 'task',
  title: id,
  description: '',
  status: '',
  order: 1,
  version: 1,
  ...(dueAt ? { dueAt } : {}),
})

describe('calendrier', () => {
  it('couvre le mois en semaines complètes commençant un lundi', () => {
    // novembre 2026 : le 1er est un dimanche
    const weeks = monthGrid(2026, 10, '2026-11-15')
    expect(weeks.every((week) => week.length === 7)).toBe(true)
    expect(weeks[0]![0]!.day).toBe('2026-10-26')
    expect(weeks[0]![6]!.day).toBe('2026-11-01')
    expect(weeks.at(-1)!.at(-1)!.day).toBe('2026-12-06')
    expect(weeks.flat().filter((cell) => cell.inMonth)).toHaveLength(30)
    expect(weeks.flat().find((cell) => cell.today)?.day).toBe('2026-11-15')
  })

  it('tient sur quatre semaines quand le mois commence un lundi et dure 28 jours', () => {
    expect(monthGrid(2027, 1, '2027-02-10')).toHaveLength(4)
  })

  it('classe les éléments par jour UTC et met à part ceux sans échéance', () => {
    const { byDay, undated } = itemsByDay([
      item('a', '2026-11-02T00:00:00Z'),
      item('b', '2026-11-02T23:30:00Z'),
      item('c', '2026-11-03T00:00:00Z'),
      item('d'),
    ])
    expect(byDay.get('2026-11-02')!.map((entry) => entry.id)).toEqual(['a', 'b'])
    expect(byDay.get('2026-11-03')!.map((entry) => entry.id)).toEqual(['c'])
    expect(undated.map((entry) => entry.id)).toEqual(['d'])
  })

  it('nomme les jours proches et les autres en toutes lettres', () => {
    expect(dayLabel('2026-11-15', '2026-11-15')).toBe('Aujourd’hui')
    expect(dayLabel('2026-11-16', '2026-11-15')).toBe('Demain')
    expect(dayLabel('2026-11-14', '2026-11-15')).toBe('Hier')
    expect(dayLabel('2026-11-20', '2026-11-15')).toBe('vendredi 20 novembre')
    expect(monthLabel(2026, 10)).toBe('novembre 2026')
    expect(dayKey(2026, 10, 5)).toBe('2026-11-05')
  })
})
