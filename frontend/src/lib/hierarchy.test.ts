import { describe, expect, it } from 'vitest'
import type { OrganizationItem } from '@/lib/api'
import {
  ancestorsOf,
  descendantIds,
  parentCandidates,
  parentChoices,
  siblingPosition,
  siblingsOf,
} from './hierarchy'

const item = (id: string, parentId?: string, listId = 'l1'): OrganizationItem => ({
  id,
  listId,
  type: 'task',
  title: id,
  description: '',
  status: '',
  order: 1,
  version: 1,
  ...(parentId ? { parentId } : {}),
})

const items = [item('a'), item('b', 'a'), item('c', 'b'), item('d'), item('e', undefined, 'l2')]

describe('hierarchy', () => {
  it('finds all the descendants', () => {
    expect([...descendantIds(items, 'a')].sort()).toEqual(['b', 'c'])
    expect([...descendantIds(items, 'c')]).toEqual([])
  })

  it('resists a loop in the data', () => {
    const loop = [item('x', 'y'), item('y', 'x')]
    expect([...descendantIds(loop, 'x')].sort()).toEqual(['x', 'y'])
  })

  it('leaves the item, its descendants and the other lists out of the possible parents', () => {
    expect(parentCandidates(items, items[0]!).map((entry) => entry.id)).toEqual(['d'])
    expect(parentCandidates(items, items[3]!).map((entry) => entry.id)).toEqual(['a', 'b', 'c'])
  })

  it('lists the possible parents in tree order, with cycles disabled and their reason', () => {
    const choices = parentChoices(items, items[0]!)
    expect(choices.map((choice) => [choice.item.id, choice.level])).toEqual([
      ['a', 0],
      ['b', 1],
      ['c', 2],
      ['d', 0],
    ])
    expect(choices.map((choice) => Boolean(choice.reason))).toEqual([true, true, true, false])
    expect(choices[1]!.reason).toContain('cycle')
  })

  it('goes up the chain of parents', () => {
    expect(ancestorsOf(items, items[2]!).map((entry) => entry.id)).toEqual(['b', 'a'])
    expect(ancestorsOf([item('x', 'y'), item('y', 'x')], item('x', 'y'))).toHaveLength(1)
  })

  it('sorts the siblings by order and tells whether they can move', () => {
    const ranked = [
      { ...item('a'), order: 3 },
      { ...item('b'), order: 1 },
      { ...item('c'), order: 2 },
      { ...item('child', 'a'), order: 1 },
    ]
    expect(siblingsOf(ranked, ranked[0]!).map((entry) => entry.id)).toEqual(['b', 'c', 'a'])
    expect(siblingPosition(ranked, ranked[1]!)).toEqual({ canUp: false, canDown: true })
    expect(siblingPosition(ranked, ranked[0]!)).toEqual({ canUp: true, canDown: false })
    expect(siblingPosition(ranked, ranked[3]!)).toEqual({ canUp: false, canDown: false })
  })
})
