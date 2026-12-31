import { describe, expect, it } from 'vitest'
import type { OrganizationFolder, OrganizationList, OrganizationSpace } from '@/lib/api'
import {
  itemParam,
  legacyItemPath,
  listLocation,
  listSegments,
  matchesItemParam,
  resolveListSegments,
  routeListId,
  viewIdFromParam,
  viewParam,
  type Hierarchy,
} from '@/lib/locations'

const space = (id: string, slug?: string, order = 0) =>
  ({ id, slug, name: id, order, version: 1 }) as unknown as OrganizationSpace
const folder = (id: string, spaceId: string, slug?: string) =>
  ({ id, spaceId, slug, name: id, version: 1 }) as unknown as OrganizationFolder
const list = (id: string, spaceId: string, folderId = '', slug?: string, order = 0) =>
  ({ id, spaceId, folderId, slug, name: id, order, version: 1 }) as unknown as OrganizationList

const hierarchy: Hierarchy = {
  spaces: [space('s1', 'maison'), space('s2')],
  folders: [folder('f1', 's1', 'achats'), folder('f2', 's2')],
  lists: [
    list('l1', 's1', 'f1', 'courses'),
    list('l2', 's1', '', 'taches', 1),
    list('l3', 's2', 'f2'),
    list('l4', 's1', 'f1'),
    list('orphan', ''),
  ],
}

describe('adresses des listes', () => {
  it('compose les segments avec le slug de chaque niveau, à défaut l’identifiant', () => {
    expect(listSegments(hierarchy, 'l1')).toEqual(['maison', 'achats', 'courses'])
    expect(listSegments(hierarchy, 'l2')).toEqual(['maison', 'taches'])
    expect(listSegments(hierarchy, 'l3')).toEqual(['s2', 'f2', 'l3'])
    expect(listSegments(hierarchy, 'l4')).toEqual(['maison', 'achats', 'l4'])
    expect(listSegments(hierarchy, 'orphan')).toBeNull()
  })

  it('retrouve la liste d’une adresse lisible ou à identifiants', () => {
    expect(resolveListSegments(hierarchy, ['maison', 'achats', 'courses'])).toBe('l1')
    expect(resolveListSegments(hierarchy, ['s1', 'f1', 'l1'])).toBe('l1')
    expect(resolveListSegments(hierarchy, ['maison', 'taches'])).toBe('l2')
    expect(resolveListSegments(hierarchy, ['s2', 'f2', 'l3'])).toBe('l3')
    // une liste d'un dossier n'est pas adressable comme liste directe de l'espace
    expect(resolveListSegments(hierarchy, ['maison', 'courses'])).toBe('')
    expect(resolveListSegments(hierarchy, ['inconnu', 'x'])).toBe('')
    expect(resolveListSegments(hierarchy, ['maison', 'a', 'b', 'c'])).toBe('')
    // l'adresse d'un espace ouvre sa première liste
    expect(resolveListSegments(hierarchy, ['maison'])).toBe('l2')
  })

  it('construit l’adresse avec ses paramètres, ou garde l’adresse historique', () => {
    expect(
      listLocation(hierarchy, 'l1', {
        listId: 'l1',
        item: 'HS-12',
        view: 'house:install:l1:board',
        add: undefined,
      }),
    ).toEqual({
      name: 'liste',
      params: { segments: ['maison', 'achats', 'courses'] },
      query: { item: 'HS-12', view: 'board' },
    })
    expect(listLocation(hierarchy, 'orphan', { item: 'x' })).toEqual({
      path: '/listes',
      query: { listId: 'orphan', item: 'x' },
    })
  })

  it('lit la liste de la route courante', () => {
    expect(
      routeListId(hierarchy, {
        name: 'liste',
        params: { segments: ['maison', 'achats', 'courses'] },
        query: {},
      }),
    ).toBe('l1')
    expect(routeListId(hierarchy, { name: 'listes', params: {}, query: { listId: 'l3' } })).toBe(
      'l3',
    )
  })

  it('raccourcit les vues standard et désigne l’élément par son numéro public', () => {
    expect(viewParam('house:install:l1:table', 'l1')).toBe('table')
    expect(viewParam('view-42', 'l1')).toBe('view-42')
    expect(viewParam('builtin:board:l1', 'l1')).toBe('board')
    expect(viewParam('builtin:board:l2', 'l1')).toBe('builtin:board:l2')
    expect(viewIdFromParam('table', 'l1')).toBe('house:install:l1:table')
    expect(viewIdFromParam('view-42', 'l1')).toBe('view-42')
    expect(itemParam({ id: 'uuid', publicId: 'HS-12' })).toBe('HS-12')
    expect(itemParam({ id: 'uuid' })).toBe('uuid')
    expect(matchesItemParam({ id: 'uuid', publicId: 'HS-12' }, 'hs-12')).toBe(true)
    expect(matchesItemParam({ id: 'uuid', publicId: 'HS-12' }, 'uuid')).toBe(true)
    expect(matchesItemParam({ id: 'uuid' }, '')).toBe(false)
  })
})

describe('legacyItemPath', () => {
  it('keeps the former /hs/ addresses valid', () => {
    expect(legacyItemPath('HS-12')).toBe('/items/HS-12')
    expect(legacyItemPath('12')).toBe('/items/HS-12')
    expect(legacyItemPath('JWT-4')).toBe('/items/JWT-4')
  })
})
