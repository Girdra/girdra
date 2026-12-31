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
  spaces: [space('s1', 'home'), space('s2')],
  folders: [folder('f1', 's1', 'purchases'), folder('f2', 's2')],
  lists: [
    list('l1', 's1', 'f1', 'groceries'),
    list('l2', 's1', '', 'taches', 1),
    list('l3', 's2', 'f2'),
    list('l4', 's1', 'f1'),
    list('orphan', ''),
  ],
}

describe('addresses of the lists', () => {
  it('builds the segments with the slug of each level, or its id', () => {
    expect(listSegments(hierarchy, 'l1')).toEqual(['home', 'purchases', 'groceries'])
    expect(listSegments(hierarchy, 'l2')).toEqual(['home', 'taches'])
    expect(listSegments(hierarchy, 'l3')).toEqual(['s2', 'f2', 'l3'])
    expect(listSegments(hierarchy, 'l4')).toEqual(['home', 'purchases', 'l4'])
    expect(listSegments(hierarchy, 'orphan')).toBeNull()
  })

  it('finds the list of a readable address or of an address with ids', () => {
    expect(resolveListSegments(hierarchy, ['home', 'purchases', 'groceries'])).toBe('l1')
    expect(resolveListSegments(hierarchy, ['s1', 'f1', 'l1'])).toBe('l1')
    expect(resolveListSegments(hierarchy, ['home', 'taches'])).toBe('l2')
    expect(resolveListSegments(hierarchy, ['s2', 'f2', 'l3'])).toBe('l3')
    // a list in a folder cannot be addressed as a direct list of the space
    expect(resolveListSegments(hierarchy, ['home', 'groceries'])).toBe('')
    expect(resolveListSegments(hierarchy, ['inconnu', 'x'])).toBe('')
    expect(resolveListSegments(hierarchy, ['home', 'a', 'b', 'c'])).toBe('')
    // the address of a space opens its first list
    expect(resolveListSegments(hierarchy, ['home'])).toBe('l2')
  })

  it('builds the address with its parameters, or keeps the address by id', () => {
    expect(
      listLocation(hierarchy, 'l1', {
        listId: 'l1',
        item: 'HS-12',
        view: 'house:install:l1:board',
        add: undefined,
      }),
    ).toEqual({
      name: 'list',
      params: { segments: ['home', 'purchases', 'groceries'] },
      query: { item: 'HS-12', view: 'board' },
    })
    expect(listLocation(hierarchy, 'orphan', { item: 'x' })).toEqual({
      path: '/lists',
      query: { listId: 'orphan', item: 'x' },
    })
  })

  it('reads the list of the current route', () => {
    expect(
      routeListId(hierarchy, {
        name: 'list',
        params: { segments: ['home', 'purchases', 'groceries'] },
        query: {},
      }),
    ).toBe('l1')
    expect(routeListId(hierarchy, { name: 'lists', params: {}, query: { listId: 'l3' } })).toBe(
      'l3',
    )
  })

  it('shortens the standard views and refers to the item by its public number', () => {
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
