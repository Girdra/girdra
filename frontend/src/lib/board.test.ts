import { describe, expect, it } from 'vitest'
import type { ListStatus, OrganizationItem } from '@/lib/api'
import { boardColumns, completionFor, statusColor, statusRank } from './board'

const statuses: ListStatus[] = [
  { id: '1', name: 'To do', color: 'gray', group: 'active' },
  { id: '2', name: 'In progress', color: 'blue', group: 'active' },
  { id: '3', name: 'Done', color: 'green', group: 'done' },
]
const item = (
  id: string,
  status = '',
  extra: Partial<OrganizationItem> = {},
): OrganizationItem => ({
  id,
  listId: 'l',
  type: 'task',
  title: id,
  description: '',
  status,
  order: 1,
  version: 1,
  ...extra,
})

describe('boardColumns', () => {
  it('creates a column per status in the workflow order, even when empty', () => {
    const columns = boardColumns(statuses, [item('a', 'In progress')])
    expect(columns.map((column) => [column.label, column.items.length])).toEqual([
      ['To do', 0],
      ['In progress', 1],
      ['Done', 0],
    ])
    expect(columns[1]).toMatchObject({
      color: 'blue',
      group: 'active',
      defined: true,
      key: 'In progress',
    })
  })

  it('adds the statuses that only items have, sorted, then “No status”', () => {
    const columns = boardColumns(statuses, [
      item('a', 'Zebra'),
      item('b', 'Bee'),
      item('c'),
      item('d', 'To do'),
    ])
    expect(columns.map((column) => column.label)).toEqual([
      'To do',
      'In progress',
      'Done',
      'Bee',
      'Zebra',
      'No status',
    ])
    expect(columns.at(-1)).toMatchObject({ key: '', defined: false, group: 'unknown' })
    expect(columns[3]).toMatchObject({ defined: false, group: 'unknown' })
  })

  it('only shows “No status” when some items have none', () => {
    expect(boardColumns(statuses, []).map((column) => column.label)).not.toContain('No status')
  })

  it('a projection list without its own statuses takes its columns from its items', () => {
    const columns = boardColumns(
      [],
      [item('a', 'confirmed'), item('b', 'brouillon'), item('c', 'confirmed')],
    )
    expect(columns.map((column) => [column.label, column.items.length])).toEqual([
      ['brouillon', 1],
      ['confirmed', 2],
    ])
  })

  it('uses the status of the business source when it exists', () => {
    const linked = item('a', 'brut', { source: { available: true, status: 'ordered' } })
    expect(boardColumns([], [linked]).map((column) => column.label)).toEqual(['ordered'])
  })

  it('keeps the arrival order of the items in a column', () => {
    const columns = boardColumns(statuses, [item('b', 'To do'), item('a', 'To do')])
    expect(columns[0]!.items.map((entry) => entry.id)).toEqual(['b', 'a'])
  })
})

describe('statusRank', () => {
  it('sorts known, unknown then no status', () => {
    expect(statusRank(statuses, 'In progress')).toBe(1)
    expect(statusRank(statuses, 'Other')).toBe(3)
    expect(statusRank(statuses, '')).toBeGreaterThan(statusRank(statuses, 'Other'))
  })
})

describe('completionFor', () => {
  const now = () => new Date('2026-10-25T10:00:00Z')

  it('dates the completion in a done or closed status, otherwise reopens', () => {
    expect(completionFor(statuses, 'Done', now)).toBe('2026-10-25T10:00:00.000Z')
    expect(completionFor([{ id: '9', name: 'Closed', group: 'closed' }], 'Closed', now)).toBe(
      '2026-10-25T10:00:00.000Z',
    )
    expect(completionFor(statuses, 'In progress', now)).toBeNull()
    expect(completionFor(statuses, 'Inconnu', now)).toBeNull()
  })
})

describe('statusColor', () => {
  it('resolves the names of the palette and lets the hexadecimal colors through', () => {
    expect(statusColor('blue')).toBe('#3b82f6')
    expect(statusColor('#112233')).toBe('#112233')
    expect(statusColor('inconnue')).toBe('')
    expect(statusColor()).toBe('')
  })
})
