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
  status: 'À faire',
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
  it('garde l’ordre de la vue en lignes séparées et nomme le parent', () => {
    const rows = arrangeRows([all[4]!, all[1]!, all[0]!], all, 'separate')
    expect(ids(rows)).toEqual(['0:e', '1:b', '0:a'])
    expect(rows[1]!.parentTitle).toBe('A')
    expect(rows[0]!.parentTitle).toBeUndefined()
  })

  it('ne garde que les racines en mode « racine seule »', () => {
    const rows = arrangeRows(all, all, 'roots')
    expect(ids(rows)).toEqual(['0:a', '0:e'])
    expect(rows[0]!.childCount).toBe(2)
  })

  it('place les enfants sous leur parent, sur plusieurs niveaux', () => {
    expect(ids(arrangeRows([all[4]!, all[3]!, all[2]!, all[1]!, all[0]!], all, 'grouped'))).toEqual(
      ['0:e', '0:a', '1:d', '1:b', '2:c'],
    )
  })

  it('ne propose pas de repli en mode groupé, mais en mode arbre', () => {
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

  it('masque les descendants d’un parent replié', () => {
    const rows = arrangeRows(all, all, 'tree', new Set(['a']))
    expect(ids(rows)).toEqual(['0:a', '0:e'])
    expect(rows[0]!.expanded).toBe(false)
    expect(ids(arrangeRows(all, all, 'tree', new Set(['b'])))).toEqual(['0:a', '1:b', '1:d', '0:e'])
  })

  it('fait de l’enfant dont le parent est filtré une ligne racine qui nomme son parent', () => {
    const rows = arrangeRows([all[1]!, all[2]!], all, 'grouped')
    expect(ids(rows)).toEqual(['0:b', '1:c'])
    expect(rows[0]!.parentTitle).toBe('A')
    expect(rows[1]!.parentTitle).toBeUndefined()
  })

  it('compte les enfants de la liste complète, pas seulement ceux affichés', () => {
    const rows = arrangeRows([all[0]!], all, 'grouped')
    expect(rows[0]!.childCount).toBe(2)
  })

  it('résiste à une boucle dans les données sans perdre d’élément', () => {
    const loop = [item('x', 'y'), item('y', 'x')]
    const rows = arrangeRows(loop, loop, 'tree')
    expect(rows.map((entry) => entry.item.id).sort()).toEqual(['x', 'y'])
  })
})

describe('isClosed', () => {
  const statuses = [
    { name: 'À faire', group: 'active' },
    { name: 'Terminé', group: 'done' },
    { name: 'Abandonné', group: 'closed' },
  ]
  it('ne masque que le groupe fermé', () => {
    expect(isClosed(item('a', undefined, { status: 'Terminé' }), statuses)).toBe(false)
    expect(isClosed(item('a', undefined, { status: 'Abandonné' }), statuses)).toBe(true)
    expect(isClosed(item('a'), statuses)).toBe(false)
    expect(isClosed(item('a', undefined, { status: 'Inconnu' }), statuses)).toBe(false)
  })
})
