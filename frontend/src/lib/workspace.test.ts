import { describe, expect, it } from 'vitest'
import type { OrganizationFolder, OrganizationList, OrganizationSpace } from '@/lib/api'
import {
  ORPHAN_SPACE_ID,
  ancestorsOfList,
  breadcrumbForList,
  buildWorkspaceTree,
  moveDestinations,
  nextOrder,
  pageHeading,
  reorder,
} from './workspace'

const space = (id: string, name: string, order = 0, extra = {}): OrganizationSpace => ({
  id,
  ownerId: 'o',
  name,
  description: '',
  icon: '',
  color: '',
  order,
  version: 1,
  ...extra,
})
const folder = (
  id: string,
  spaceId: string,
  name: string,
  order = 0,
  extra = {},
): OrganizationFolder => ({
  id,
  ownerId: 'o',
  spaceId,
  name,
  icon: '',
  color: '',
  order,
  version: 1,
  ...extra,
})
const list = (
  id: string,
  name: string,
  extra: Partial<OrganizationList> = {},
): OrganizationList => ({
  id,
  ownerId: 'o',
  name,
  description: '',
  domain: 'follow_up_list',
  icon: '',
  color: '',
  visibility: 'private',
  commands: [],
  version: 1,
  ...extra,
})

const spaces = [space('dev', 'Dev Hello asso', 2), space('home', 'Home', 1)]
const folders = [
  folder('finances', 'home', 'Finances', 2),
  folder('purchases', 'home', 'Purchases and quotes', 1),
  folder('sprints', 'dev', 'Sprints'),
]
const lists = [
  list('devis', 'Quotes', { spaceId: 'home', folderId: 'purchases', order: 2 }),
  list('purchases', 'Purchases', { spaceId: 'home', folderId: 'purchases', order: 1 }),
  list('groceries', 'Groceries', { spaceId: 'home' }),
  list('backlog', 'Backlog', { spaceId: 'dev', folderId: 'sprints' }),
]

describe('buildWorkspaceTree', () => {
  it('orders spaces, folders and lists by rank then by name', () => {
    const tree = buildWorkspaceTree(spaces, folders, lists)
    expect(tree.map((node) => node.name)).toEqual(['Home', 'Dev Hello asso'])
    expect(tree[0]!.folders.map((entry) => entry.folder.name)).toEqual([
      'Purchases and quotes',
      'Finances',
    ])
    expect(tree[0]!.folders[0]!.lists.map((entry) => entry.name)).toEqual(['Purchases', 'Quotes'])
    expect(tree[0]!.lists.map((entry) => entry.name)).toEqual(['Groceries'])
    expect(tree[1]!.folders[0]!.lists.map((entry) => entry.name)).toEqual(['Backlog'])
  })

  it('infers nothing from the business domain of the lists', () => {
    const tree = buildWorkspaceTree(
      [space('home', 'Home')],
      [],
      [list('a', 'Purchases', { domain: 'purchases', spaceId: 'home' })],
    )
    expect(tree.map((node) => node.name)).toEqual(['Home'])
  })

  it('ignores the archived items', () => {
    const tree = buildWorkspaceTree(
      [...spaces, space('old', 'Old', 0, { archivedAt: '2026-01-01T00:00:00Z' })],
      [...folders, folder('f', 'home', 'Archived', 0, { archivedAt: '2026-01-01T00:00:00Z' })],
      [...lists, list('gone', 'Deleted', { spaceId: 'home', archivedAt: '2026-01-01T00:00:00Z' })],
    )
    expect(tree.map((node) => node.name)).toEqual(['Home', 'Dev Hello asso'])
    expect(tree[0]!.folders).toHaveLength(2)
    expect(JSON.stringify(tree)).not.toContain('Deleted')
  })

  it('puts the lists without a known space in a last group, without hiding them', () => {
    const tree = buildWorkspaceTree(spaces, folders, [
      ...lists,
      list('libre', 'No space'),
      list('perdue', 'Unknown space', { spaceId: 'absent' }),
    ])
    const last = tree.at(-1)!
    expect(last.id).toBe(ORPHAN_SPACE_ID)
    expect(last.space).toBeNull()
    expect(last.lists.map((entry) => entry.name).sort()).toEqual(['No space', 'Unknown space'])
  })

  it('hides the active hierarchy under an archived space or folder without turning it into orphans', () => {
    const tree = buildWorkspaceTree(
      [
        space('hidden-space', 'Old', 1, { archivedAt: '2026-01-01T00:00:00Z' }),
        space('home', 'Home'),
      ],
      [
        folder('hidden-folder', 'home', 'Old folder', 1, {
          archivedAt: '2026-01-01T00:00:00Z',
        }),
        folder('live-folder', 'hidden-space', 'Active folder'),
      ],
      [
        list('under-space', 'Space list', { spaceId: 'hidden-space', folderId: 'live-folder' }),
        list('under-folder', 'Folder list', { spaceId: 'home', folderId: 'hidden-folder' }),
        list('visible', 'Visible', { spaceId: 'home' }),
      ],
    )
    expect(tree.map((node) => node.name)).toEqual(['Home'])
    expect(tree[0]!.lists.map((entry) => entry.id)).toEqual(['visible'])
    expect(JSON.stringify(tree)).not.toContain('under-space')
    expect(JSON.stringify(tree)).not.toContain('under-folder')
    expect(tree.some((node) => node.id === ORPHAN_SPACE_ID)).toBe(false)
  })

  it('puts a list whose folder no longer exists at the root of the space', () => {
    const tree = buildWorkspaceTree(
      [space('home', 'Home')],
      [],
      [list('a', 'Purchases', { spaceId: 'home', folderId: 'archived-folder' })],
    )
    expect(tree[0]!.lists.map((entry) => entry.name)).toEqual(['Purchases'])
  })

  it('creates no empty group when everything is attached', () => {
    expect(
      buildWorkspaceTree(spaces, folders, lists).some((node) => node.id === ORPHAN_SPACE_ID),
    ).toBe(false)
  })
})

describe('breadcrumb', () => {
  const tree = buildWorkspaceTree(spaces, folders, lists)

  it('follows space, folder and list', () => {
    expect(breadcrumbForList(tree, 'devis')).toEqual([
      { kind: 'space', id: 'home', label: 'Home' },
      { kind: 'folder', id: 'purchases', label: 'Purchases and quotes' },
      { kind: 'list', id: 'devis', label: 'Quotes' },
    ])
  })

  it('leaves out the folder of a list at the root and the space of an orphan list', () => {
    expect(breadcrumbForList(tree, 'groceries').map((crumb) => crumb.kind)).toEqual([
      'space',
      'list',
    ])
    const orphan = buildWorkspaceTree(spaces, folders, [list('libre', 'Free')])
    expect(breadcrumbForList(orphan, 'libre').map((crumb) => crumb.kind)).toEqual(['list'])
    expect(breadcrumbForList(tree, 'inconnue')).toEqual([])
  })

  it('lists the ancestors to unfold', () => {
    expect(ancestorsOfList(tree, 'devis')).toEqual(['home', 'purchases'])
    expect(ancestorsOfList(tree, 'groceries')).toEqual(['home'])
  })
})

describe('reorder', () => {
  const items = [
    { id: 'a', name: 'A', order: 1 },
    { id: 'b', name: 'B', order: 2 },
    { id: 'c', name: 'C', order: 3 },
  ]

  it('swaps with the neighbour and only returns the changed ranks', () => {
    expect(reorder(items, 'c', -1)).toEqual([
      { id: 'c', order: 2 },
      { id: 'b', order: 3 },
    ])
    expect(reorder(items, 'a', 1)).toEqual([
      { id: 'b', order: 1 },
      { id: 'a', order: 2 },
    ])
  })

  it('does not move at both ends or for an unknown id', () => {
    expect(reorder(items, 'a', -1)).toEqual([])
    expect(reorder(items, 'c', 1)).toEqual([])
    expect(reorder(items, 'x', 1)).toEqual([])
  })

  it('renumbers identical ranks (migration) in a stable way by name', () => {
    const flat = [
      { id: 'z', name: 'Zebra', order: 0 },
      { id: 'a', name: 'Bee', order: 0 },
    ]
    expect(reorder(flat, 'z', -1)).toEqual([
      { id: 'z', order: 1 },
      { id: 'a', order: 2 },
    ])
  })
})

describe('destinations and rank', () => {
  it('offers each space and each folder, never the group of orphans', () => {
    const tree = buildWorkspaceTree(spaces, folders, [...lists, list('libre', 'Free')])
    expect(moveDestinations(tree).map((entry) => entry.label)).toEqual([
      'Home',
      'Home / Purchases and quotes',
      'Home / Finances',
      'Dev Hello asso',
      'Dev Hello asso / Sprints',
    ])
    expect(moveDestinations(tree)[1]).toMatchObject({ spaceId: 'home', folderId: 'purchases' })
  })

  it('places a new node after the last one', () => {
    expect(nextOrder([])).toBe(1)
    expect(nextOrder([{ order: 4 }, { order: 2 }, {}])).toBe(5)
  })
})

describe('pageHeading', () => {
  const tree = buildWorkspaceTree(spaces, folders, lists)
  const titles = { '/': 'Home', '/lists': 'Spaces and lists' }

  it('shows the location of a list above its name', () => {
    expect(pageHeading('/lists', 'devis', tree, titles)).toEqual({
      title: 'Quotes',
      crumbs: [{ label: 'Home', to: '/' }, { label: 'Home' }, { label: 'Purchases and quotes' }],
    })
  })

  it('only shows the space for a list at the root of the space', () => {
    expect(pageHeading('/lists', 'groceries', tree, titles).crumbs).toEqual([
      { label: 'Home', to: '/' },
      { label: 'Home' },
    ])
  })

  it('falls back to the title of the page when the list is unknown or missing', () => {
    expect(pageHeading('/lists', 'inconnue', tree, titles).title).toBe('Spaces and lists')
    expect(pageHeading('/lists', '', tree, titles).title).toBe('Spaces and lists')
  })

  it('does not repeat the home page in its own breadcrumb', () => {
    expect(pageHeading('/', '', tree, titles)).toEqual({ title: 'Home', crumbs: [] })
  })

  it('does not repeat the current title in the breadcrumb', () => {
    expect(pageHeading('/lists', '', tree, titles)).toEqual({
      title: 'Spaces and lists',
      crumbs: [{ label: 'Home', to: '/' }],
    })
  })

  it('gives an explicit title to the pages outside the main navigation', () => {
    expect(pageHeading('/archive', '', tree, titles).title).toBe('Archive')
    expect(pageHeading('/apps/calendar', '', tree, titles).title).toBe('Calendar')
  })

  it('links a settings page to the Settings page', () => {
    const withSettings = { ...titles, '/settings': 'Settings' }
    expect(pageHeading('/settings/types', '', tree, withSettings)).toEqual({
      title: 'Item types',
      crumbs: [
        { label: 'Home', to: '/' },
        { label: 'Settings', to: '/settings' },
      ],
    })
  })

  it('does not settle for a generic title for an unknown page', () => {
    expect(pageHeading('/ailleurs', '', tree, titles)).toEqual({
      title: 'Girdra',
      crumbs: [{ label: 'Home', to: '/' }],
    })
  })
})
