import { describe, expect, it } from 'vitest'
import type { OrganizationItem } from '@/lib/api'
import { arrangeRows, isClosed } from './itemRows'

const item = (
  id: string,
  parentId?: string,
  extra: Partial<OrganizationItem> = {},
): OrganizationItem => ({
  id,
  listId: 'l',
  type: 'task',
  title: id.toUpperCase(),
  description: '',
  status: 'To do',
  order: 1,
  version: 1,
  ...(parentId ? { parentId } : {}),
  ...extra,
})
// a ─ b ─ c ; a ─ d ; e (racine)
const all = [
  item('a', undefined, { isParent: true }),
  item('b', 'a', { depth: 1 }),
  item('c', 'b', { depth: 2 }),
  item('d', 'a', { depth: 1 }),
  item('e'),
]
const ids = (rows: ReturnType<typeof arrangeRows>) =>
  rows.map((entry) => `${entry.depth}:${entry.item.id}`)

describe('arrangeRows', () => {
  it('keeps the order of the view as separate rows and names the parent', () => {
    const rows = arrangeRows([all[4]!, all[1]!, all[0]!], all, 'separate')
    expect(ids(rows)).toEqual(['0:e', '1:b', '0:a'])
    expect(rows[1]!.parentTitle).toBe('A')
    expect(rows[0]!.parentTitle).toBeUndefined()
  })

  it('only keeps the roots in “root only” mode', () => {
    const rows = arrangeRows(all, all, 'roots')
    expect(ids(rows)).toEqual(['0:a', '0:e'])
    expect(rows[0]!.childCount).toBe(2)
  })

  it('places the children under their parent, on several levels', () => {
    expect(ids(arrangeRows([all[4]!, all[3]!, all[2]!, all[1]!, all[0]!], all, 'grouped'))).toEqual(
      ['0:e', '0:a', '1:d', '1:b', '2:c'],
    )
  })

  it('offers no folding in group mode, but offers it in tree mode', () => {
    expect(arrangeRows(all, all, 'grouped').every((entry) => entry.expanded === null)).toBe(true)
    const tree = arrangeRows(all, all, 'tree')
    expect(tree.map((entry) => [entry.item.id, entry.expanded])).toEqual([
      ['a', true],
      ['b', true],
      ['c', null],
      ['d', null],
      ['e', null],
    ])
  })

  it('hides the descendants of a folded parent', () => {
    const rows = arrangeRows(all, all, 'tree', new Set(['a']))
    expect(ids(rows)).toEqual(['0:a', '0:e'])
    expect(rows[0]!.expanded).toBe(false)
    expect(ids(arrangeRows(all, all, 'tree', new Set(['b'])))).toEqual(['0:a', '1:b', '1:d', '0:e'])
  })

  it('turns a child whose parent is filtered out into a root row that names its parent', () => {
    const rows = arrangeRows([all[1]!, all[2]!], all, 'grouped')
    expect(ids(rows)).toEqual(['0:b', '1:c'])
    expect(rows[0]!.parentTitle).toBe('A')
    expect(rows[1]!.parentTitle).toBeUndefined()
  })

  it('counts the children of the full list, not only the displayed ones', () => {
    const rows = arrangeRows([all[0]!], all, 'grouped')
    expect(rows[0]!.childCount).toBe(2)
  })

  it('resists a loop in the data without losing an item', () => {
    const loop = [item('x', 'y'), item('y', 'x')]
    const rows = arrangeRows(loop, loop, 'tree')
    expect(rows.map((entry) => entry.item.id).sort()).toEqual(['x', 'y'])
  })
})

describe('isClosed', () => {
  const statuses = [
    { name: 'To do', group: 'active' },
    { name: 'Done', group: 'done' },
    { name: 'Abandoned', group: 'closed' },
  ]
  it('only hides the closed group', () => {
    expect(isClosed(item('a', undefined, { status: 'Done' }), statuses)).toBe(false)
    expect(isClosed(item('a', undefined, { status: 'Abandoned' }), statuses)).toBe(true)
    expect(isClosed(item('a'), statuses)).toBe(false)
    expect(isClosed(item('a', undefined, { status: 'Inconnu' }), statuses)).toBe(false)
  })
})
