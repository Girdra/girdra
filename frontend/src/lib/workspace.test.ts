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

const spaces = [space('dev', 'Dev Hello asso', 2), space('home', 'Maison', 1)]
const folders = [
  folder('finances', 'home', 'Finances', 2),
  folder('achats', 'home', 'Achats et devis', 1),
  folder('sprints', 'dev', 'Sprints'),
]
const lists = [
  list('devis', 'Devis', { spaceId: 'home', folderId: 'achats', order: 2 }),
  list('achats', 'Achats', { spaceId: 'home', folderId: 'achats', order: 1 }),
  list('courses', 'Courses', { spaceId: 'home' }),
  list('backlog', 'Backlog', { spaceId: 'dev', folderId: 'sprints' }),
]

describe('buildWorkspaceTree', () => {
  it('ordonne espaces, dossiers et listes par rang puis par nom', () => {
    const tree = buildWorkspaceTree(spaces, folders, lists)
    expect(tree.map((node) => node.name)).toEqual(['Maison', 'Dev Hello asso'])
    expect(tree[0]!.folders.map((entry) => entry.folder.name)).toEqual([
      'Achats et devis',
      'Finances',
    ])
    expect(tree[0]!.folders[0]!.lists.map((entry) => entry.name)).toEqual(['Achats', 'Devis'])
    expect(tree[0]!.lists.map((entry) => entry.name)).toEqual(['Courses'])
    expect(tree[1]!.folders[0]!.lists.map((entry) => entry.name)).toEqual(['Backlog'])
  })

  it('ne déduit rien du domaine métier des listes', () => {
    const tree = buildWorkspaceTree(
      [space('home', 'Maison')],
      [],
      [list('a', 'Achats', { domain: 'purchases', spaceId: 'home' })],
    )
    expect(tree.map((node) => node.name)).toEqual(['Maison'])
  })

  it('ignore les éléments archivés', () => {
    const tree = buildWorkspaceTree(
      [...spaces, space('old', 'Ancien', 0, { archivedAt: '2026-01-01T00:00:00Z' })],
      [...folders, folder('f', 'home', 'Archivé', 0, { archivedAt: '2026-01-01T00:00:00Z' })],
      [
        ...lists,
        list('gone', 'Supprimée', { spaceId: 'home', archivedAt: '2026-01-01T00:00:00Z' }),
      ],
    )
    expect(tree.map((node) => node.name)).toEqual(['Maison', 'Dev Hello asso'])
    expect(tree[0]!.folders).toHaveLength(2)
    expect(JSON.stringify(tree)).not.toContain('Supprimée')
  })

  it('range dans un dernier groupe les listes sans espace connu, sans les masquer', () => {
    const tree = buildWorkspaceTree(spaces, folders, [
      ...lists,
      list('libre', 'Sans espace'),
      list('perdue', 'Espace inconnu', { spaceId: 'absent' }),
    ])
    const last = tree.at(-1)!
    expect(last.id).toBe(ORPHAN_SPACE_ID)
    expect(last.space).toBeNull()
    expect(last.lists.map((entry) => entry.name).sort()).toEqual(['Espace inconnu', 'Sans espace'])
  })

  it('masque la hiérarchie active sous un espace ou dossier archivé sans la convertir en orphelins', () => {
    const tree = buildWorkspaceTree(
      [
        space('hidden-space', 'Ancien', 1, { archivedAt: '2026-01-01T00:00:00Z' }),
        space('home', 'Maison'),
      ],
      [
        folder('hidden-folder', 'home', 'Ancien dossier', 1, {
          archivedAt: '2026-01-01T00:00:00Z',
        }),
        folder('live-folder', 'hidden-space', 'Dossier actif'),
      ],
      [
        list('under-space', 'Liste espace', { spaceId: 'hidden-space', folderId: 'live-folder' }),
        list('under-folder', 'Liste dossier', { spaceId: 'home', folderId: 'hidden-folder' }),
        list('visible', 'Visible', { spaceId: 'home' }),
      ],
    )
    expect(tree.map((node) => node.name)).toEqual(['Maison'])
    expect(tree[0]!.lists.map((entry) => entry.id)).toEqual(['visible'])
    expect(JSON.stringify(tree)).not.toContain('under-space')
    expect(JSON.stringify(tree)).not.toContain('under-folder')
    expect(tree.some((node) => node.id === ORPHAN_SPACE_ID)).toBe(false)
  })

  it('met à la racine de l’espace une liste dont le dossier n’existe plus', () => {
    const tree = buildWorkspaceTree(
      [space('home', 'Maison')],
      [],
      [list('a', 'Achats', { spaceId: 'home', folderId: 'dossier-archive' })],
    )
    expect(tree[0]!.lists.map((entry) => entry.name)).toEqual(['Achats'])
  })

  it('ne crée pas de groupe vide quand tout est rattaché', () => {
    expect(
      buildWorkspaceTree(spaces, folders, lists).some((node) => node.id === ORPHAN_SPACE_ID),
    ).toBe(false)
  })
})

describe('fil d’Ariane', () => {
  const tree = buildWorkspaceTree(spaces, folders, lists)

  it('suit espace, dossier et liste', () => {
    expect(breadcrumbForList(tree, 'devis')).toEqual([
      { kind: 'space', id: 'home', label: 'Maison' },
      { kind: 'folder', id: 'achats', label: 'Achats et devis' },
      { kind: 'list', id: 'devis', label: 'Devis' },
    ])
  })

  it('omet le dossier d’une liste à la racine et l’espace d’une liste orpheline', () => {
    expect(breadcrumbForList(tree, 'courses').map((crumb) => crumb.kind)).toEqual(['space', 'list'])
    const orphan = buildWorkspaceTree(spaces, folders, [list('libre', 'Libre')])
    expect(breadcrumbForList(orphan, 'libre').map((crumb) => crumb.kind)).toEqual(['list'])
    expect(breadcrumbForList(tree, 'inconnue')).toEqual([])
  })

  it('liste les ancêtres à déplier', () => {
    expect(ancestorsOfList(tree, 'devis')).toEqual(['home', 'achats'])
    expect(ancestorsOfList(tree, 'courses')).toEqual(['home'])
  })
})

describe('reorder', () => {
  const items = [
    { id: 'a', name: 'A', order: 1 },
    { id: 'b', name: 'B', order: 2 },
    { id: 'c', name: 'C', order: 3 },
  ]

  it('échange avec le voisin et ne renvoie que les rangs modifiés', () => {
    expect(reorder(items, 'c', -1)).toEqual([
      { id: 'c', order: 2 },
      { id: 'b', order: 3 },
    ])
    expect(reorder(items, 'a', 1)).toEqual([
      { id: 'b', order: 1 },
      { id: 'a', order: 2 },
    ])
  })

  it('ne bouge pas aux extrémités ni pour un id inconnu', () => {
    expect(reorder(items, 'a', -1)).toEqual([])
    expect(reorder(items, 'c', 1)).toEqual([])
    expect(reorder(items, 'x', 1)).toEqual([])
  })

  it('renumérote des rangs identiques (migration) de façon stable par nom', () => {
    const flat = [
      { id: 'z', name: 'Zèbre', order: 0 },
      { id: 'a', name: 'Abeille', order: 0 },
    ]
    expect(reorder(flat, 'z', -1)).toEqual([
      { id: 'z', order: 1 },
      { id: 'a', order: 2 },
    ])
  })
})

describe('destinations et rang', () => {
  it('propose chaque espace et chaque dossier, jamais le groupe des orphelines', () => {
    const tree = buildWorkspaceTree(spaces, folders, [...lists, list('libre', 'Libre')])
    expect(moveDestinations(tree).map((entry) => entry.label)).toEqual([
      'Maison',
      'Maison / Achats et devis',
      'Maison / Finances',
      'Dev Hello asso',
      'Dev Hello asso / Sprints',
    ])
    expect(moveDestinations(tree)[1]).toMatchObject({ spaceId: 'home', folderId: 'achats' })
  })

  it('place un nouveau nœud après le dernier', () => {
    expect(nextOrder([])).toBe(1)
    expect(nextOrder([{ order: 4 }, { order: 2 }, {}])).toBe(5)
  })
})

describe('pageHeading', () => {
  const tree = buildWorkspaceTree(spaces, folders, lists)
  const titles = { '/': 'Accueil', '/listes': 'Espaces et listes' }

  it('montre l’emplacement d’une liste au-dessus de son nom', () => {
    expect(pageHeading('/listes', 'devis', tree, titles)).toEqual({
      title: 'Devis',
      crumbs: [{ label: 'Accueil', to: '/' }, { label: 'Maison' }, { label: 'Achats et devis' }],
    })
  })

  it('ne montre que l’espace pour une liste à la racine de l’espace', () => {
    expect(pageHeading('/listes', 'courses', tree, titles).crumbs).toEqual([
      { label: 'Accueil', to: '/' },
      { label: 'Maison' },
    ])
  })

  it('retombe sur le titre de la page quand la liste est inconnue ou absente', () => {
    expect(pageHeading('/listes', 'inconnue', tree, titles).title).toBe('Espaces et listes')
    expect(pageHeading('/listes', '', tree, titles).title).toBe('Espaces et listes')
  })

  it('ne répète pas l’accueil dans son propre fil d’Ariane', () => {
    expect(pageHeading('/', '', tree, titles)).toEqual({ title: 'Accueil', crumbs: [] })
  })

  it('ne répète pas le titre courant dans le fil d’Ariane', () => {
    expect(pageHeading('/listes', '', tree, titles)).toEqual({
      title: 'Espaces et listes',
      crumbs: [{ label: 'Accueil', to: '/' }],
    })
  })

  it('donne un titre explicite aux pages hors navigation principale', () => {
    expect(pageHeading('/archives', '', tree, titles).title).toBe('Archives')
    expect(pageHeading('/apps/calendrier', '', tree, titles).title).toBe('Calendrier')
  })

  it('relie une sous-page de paramètres à la page Paramètres', () => {
    const withSettings = { ...titles, '/parametres': 'Paramètres' }
    expect(pageHeading('/parametres/types', '', tree, withSettings)).toEqual({
      title: 'Types de tâches',
      crumbs: [
        { label: 'Accueil', to: '/' },
        { label: 'Paramètres', to: '/parametres' },
      ],
    })
  })

  it('ne se contente pas d’un titre générique pour une page inconnue', () => {
    expect(pageHeading('/ailleurs', '', tree, titles)).toEqual({
      title: 'Girdra',
      crumbs: [{ label: 'Accueil', to: '/' }],
    })
  })
})
