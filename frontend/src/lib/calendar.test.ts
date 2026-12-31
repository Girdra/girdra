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
  it('covers the month with full weeks starting on a Monday', () => {
    // November 2026: the 1st is a Sunday
    const weeks = monthGrid(2026, 10, '2026-11-15')
    expect(weeks.every((week) => week.length === 7)).toBe(true)
    expect(weeks[0]![0]!.day).toBe('2026-10-26')
    expect(weeks[0]![6]!.day).toBe('2026-11-01')
    expect(weeks.at(-1)!.at(-1)!.day).toBe('2026-12-06')
    expect(weeks.flat().filter((cell) => cell.inMonth)).toHaveLength(30)
    expect(weeks.flat().find((cell) => cell.today)?.day).toBe('2026-11-15')
  })

  it('fits in four weeks when the month starts on a Monday and lasts 28 days', () => {
    expect(monthGrid(2027, 1, '2027-02-10')).toHaveLength(4)
  })

  it('sorts the items by UTC day and separates the ones without a due date', () => {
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

  it('names the near days, and writes the others in full', () => {
    expect(dayLabel('2026-11-15', '2026-11-15')).toBe('Today')
    expect(dayLabel('2026-11-16', '2026-11-15')).toBe('Tomorrow')
    expect(dayLabel('2026-11-14', '2026-11-15')).toBe('Yesterday')
    expect(dayLabel('2026-11-20', '2026-11-15')).toBe('Friday, November 20')
    expect(monthLabel(2026, 10)).toBe('November 2026')
    expect(dayKey(2026, 10, 5)).toBe('2026-11-05')
  })
})
