import { describe, expect, it } from 'vitest'
import { boardColumns, cellText, columnsOf } from './portalViews'
import type { PublicItem, PublicList } from '@/types/api'

const list: PublicList = {
  id: 'l1',
  name: 'Roadmap',
  statuses: [
    { id: 'todo', name: 'Planned' },
    { id: 'done', name: 'Shipped' },
  ],
  types: [],
  acceptsRequests: true,
  acceptsComments: false,
  views: [],
}
const item = (id: string, status: string): PublicItem => ({
  id,
  publicId: `GIR-${id}`,
  listId: 'l1',
  type: 'Feature',
  title: `Item ${id}`,
  status: { id: status, name: status },
  fields: [{ id: 'f1', name: 'Size', type: 'number', value: '9' }],
  createdAt: '2027-01-01T00:00:00Z',
  updatedAt: '2027-01-01T00:00:00Z',
  votes: 3,
  voted: false,
})

describe('portalViews', () => {
  it('groups by published status and hides the empty columns unless asked', () => {
    const items = [item('1', 'todo')]
    expect(boardColumns(list, items, false).map((c) => c.status.id)).toEqual(['todo'])
    expect(boardColumns(list, items, true).map((c) => c.status.id)).toEqual(['todo', 'done'])
  })

  it('takes the columns of the view, names a field and always keeps the title', () => {
    const view = {
      id: 'v',
      name: 'V',
      kind: 'table' as const,
      showEmptyColumns: false,
      columns: [{ field: 'field:f1' }, { field: 'status', label: 'State' }],
    }
    const columns = columnsOf(view, list, [item('1', 'todo')])
    expect(columns.map((c) => c.field)).toEqual(['title', 'field:f1', 'status'])
    expect(columns.map((c) => c.label)).toEqual(['Title', 'Size', 'State'])
  })

  it('has default columns, with the votes when the list takes requests', () => {
    expect(columnsOf(undefined, list, []).map((c) => c.field)).toEqual([
      'publicId',
      'title',
      'status',
      'type',
      'portalVotes',
    ])
  })

  it('reads a cell, and an unknown field is empty', () => {
    const value = item('1', 'todo')
    expect(cellText(value, 'field:f1')).toBe('9')
    expect(cellText(value, 'portalVotes')).toBe('3')
    expect(cellText(value, 'field:none')).toBe('')
  })
})
