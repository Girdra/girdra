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

describe('hiérarchie', () => {
  it('trouve tous les descendants', () => {
    expect([...descendantIds(items, 'a')].sort()).toEqual(['b', 'c'])
    expect([...descendantIds(items, 'c')]).toEqual([])
  })

  it('résiste à une boucle dans les données', () => {
    const loop = [item('x', 'y'), item('y', 'x')]
    expect([...descendantIds(loop, 'x')].sort()).toEqual(['x', 'y'])
  })

  it('exclut l’item, ses descendants et les autres listes des parents possibles', () => {
    expect(parentCandidates(items, items[0]!).map((entry) => entry.id)).toEqual(['d'])
    expect(parentCandidates(items, items[3]!).map((entry) => entry.id)).toEqual(['a', 'b', 'c'])
  })

  it('liste les parents possibles dans l’ordre de l’arbre, cycles désactivés avec leur raison', () => {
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

  it('remonte la chaîne des parents', () => {
    expect(ancestorsOf(items, items[2]!).map((entry) => entry.id)).toEqual(['b', 'a'])
    expect(ancestorsOf([item('x', 'y'), item('y', 'x')], item('x', 'y'))).toHaveLength(1)
  })

  it('range les frères par ordre et dit s’ils peuvent bouger', () => {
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
