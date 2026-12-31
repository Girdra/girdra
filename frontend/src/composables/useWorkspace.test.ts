import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { OrganizationFolder, OrganizationList, OrganizationSpace } from '@/lib/api'
import { WORKSPACE_CHANGED, useWorkspace } from './useWorkspace'

const mocks = vi.hoisted(() => ({
  listOrganizationSpaces: vi.fn(),
  listOrganizationFolders: vi.fn(),
  listOrganizationLists: vi.fn(),
  createOrganizationSpace: vi.fn(),
  createOrganizationFolder: vi.fn(),
  createOrganizationList: vi.fn(),
  saveOrganizationSpace: vi.fn(),
  saveOrganizationFolder: vi.fn(),
  saveOrganizationList: vi.fn(),
  moveOrganizationList: vi.fn(),
  moveOrganizationFolder: vi.fn(),
  reorderOrganizationHierarchy: vi.fn(),
  archiveOrganizationSpace: vi.fn(),
  archiveOrganizationFolder: vi.fn(),
  archiveOrganizationList: vi.fn(),
}))
vi.mock('@/lib/api', () => ({
  ApiError: class ApiError extends Error {
    constructor(
      message: string,
      readonly status: number,
    ) {
      super(message)
    }
  },
  api: mocks,
}))
const { ApiError } = await import('@/lib/api')

const space = (id: string, name: string, order = 0): OrganizationSpace => ({
  id,
  ownerId: 'o',
  name,
  description: '',
  icon: '',
  color: '',
  order,
  version: 1,
})
const folder = (id: string, spaceId: string, name: string, order = 0): OrganizationFolder => ({
  id,
  ownerId: 'o',
  spaceId,
  name,
  icon: '',
  color: '',
  order,
  version: 1,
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

function seed() {
  mocks.listOrganizationSpaces.mockResolvedValue([
    space('home', 'Maison', 1),
    space('dev', 'Dev', 2),
  ])
  mocks.listOrganizationFolders.mockResolvedValue([folder('achats', 'home', 'Achats', 1)])
  mocks.listOrganizationLists.mockResolvedValue([
    list('a', 'Achats', { spaceId: 'home', folderId: 'achats', order: 1 }),
    list('b', 'Devis', { spaceId: 'home', folderId: 'achats', order: 2 }),
    list('c', 'Courses', { spaceId: 'home', order: 1 }),
    list('old', 'Archivée', { spaceId: 'home', archivedAt: '2026-01-01T00:00:00Z' }),
  ])
  mocks.reorderOrganizationHierarchy.mockImplementation(
    (_kind: string, targets: Array<{ id: string; version: number; order: number }>) =>
      Promise.resolve(targets.map((target) => ({ ...target, version: target.version + 1 }))),
  )
}

describe('useWorkspace', () => {
  beforeEach(async () => {
    for (const mock of Object.values(mocks)) mock.mockReset()
    seed()
    const workspace = useWorkspace()
    workspace.spaces.value = []
    workspace.folders.value = []
    workspace.lists.value = []
    workspace.notice.value = ''
    await workspace.load()
  })

  it('charge espaces, dossiers et listes actives en un arbre', () => {
    const { tree, lists, loaded } = useWorkspace()
    expect(loaded.value).toBe(true)
    expect(mocks.listOrganizationSpaces).toHaveBeenCalledWith('all')
    expect(mocks.listOrganizationFolders).toHaveBeenCalledWith('all')
    expect(lists.value.map((entry) => entry.id)).toEqual(['a', 'b', 'c'])
    expect(tree.value.map((node) => node.name)).toEqual(['Maison', 'Dev'])
    expect(tree.value[0]!.folders[0]!.lists.map((entry) => entry.name)).toEqual(['Achats', 'Devis'])
  })

  it('signale un échec de chargement sans perdre l’arbre déjà affiché', async () => {
    const workspace = useWorkspace()
    mocks.listOrganizationFolders.mockRejectedValue(new Error('réseau'))
    await workspace.load()
    expect(workspace.notice.value).toBe('Impossible de charger l’arborescence.')
    expect(workspace.tree.value).toHaveLength(2)
  })

  it('garde les listes quand la hiérarchie est indisponible, pour la palette de commandes', async () => {
    const workspace = useWorkspace()
    workspace.spaces.value = []
    workspace.folders.value = []
    workspace.lists.value = []
    mocks.listOrganizationSpaces.mockRejectedValue(new Error('404'))
    mocks.listOrganizationFolders.mockResolvedValue({ detail: 'pas un tableau' })
    await workspace.load()
    expect(workspace.lists.value.map((entry) => entry.id)).toEqual(['a', 'b', 'c'])
    expect(workspace.notice.value).toBe('Impossible de charger l’arborescence.')
    expect(workspace.tree.value.map((node) => node.name)).toEqual(['Autres listes'])
  })

  it('garde les anciennes listes quand leur chargement échoue', async () => {
    const workspace = useWorkspace()
    mocks.listOrganizationLists.mockRejectedValue(new Error('réseau'))
    await workspace.load()
    expect(workspace.lists.value).toHaveLength(3)
    expect(workspace.notice.value).toBe('Impossible de charger l’arborescence.')
  })

  it('absorbe une API incomplète sans erreur non gérée', async () => {
    const workspace = useWorkspace()
    mocks.listOrganizationSpaces.mockImplementation(() => {
      throw new TypeError('api.listOrganizationSpaces is not a function')
    })
    window.dispatchEvent(new Event('girdra:productivity-commands-changed'))
    await workspace.load()
    await new Promise((resolve) => setTimeout(resolve, 0))
    // Vitest fails the whole run on an unhandled rejection, which is what this guards against.
    expect(workspace.notice.value).toBe('Impossible de charger l’arborescence.')
    expect(workspace.lists.value).toHaveLength(3)
  })

  it('partage une seule requête entre chargements simultanés', async () => {
    const workspace = useWorkspace()
    mocks.listOrganizationSpaces.mockClear()
    await Promise.all([workspace.load(), workspace.load(), workspace.load()])
    expect(mocks.listOrganizationSpaces).toHaveBeenCalledTimes(1)
  })

  it('crée un espace à la fin et prévient les autres vues', async () => {
    const workspace = useWorkspace()
    const changed = vi.fn()
    window.addEventListener(WORKSPACE_CHANGED, changed)
    mocks.createOrganizationSpace.mockResolvedValue(space('hello', 'Dev Hello asso', 3))
    const created = await workspace.createSpace({
      name: 'Dev Hello asso',
      description: '',
      icon: 'code',
      color: 'blue',
    })
    window.removeEventListener(WORKSPACE_CHANGED, changed)
    expect(mocks.createOrganizationSpace).toHaveBeenCalledWith(
      expect.objectContaining({ name: 'Dev Hello asso', icon: 'code', order: 3 }),
    )
    expect(created?.id).toBe('hello')
    expect(workspace.tree.value.map((node) => node.name)).toEqual([
      'Maison',
      'Dev',
      'Dev Hello asso',
    ])
    expect(changed).toHaveBeenCalledTimes(1)
  })

  it('crée un dossier dans son espace puis une liste dans ce dossier, à la fin', async () => {
    const workspace = useWorkspace()
    mocks.createOrganizationFolder.mockResolvedValue(folder('finances', 'home', 'Finances', 2))
    await workspace.createFolder('home', { name: 'Finances', icon: '', color: '' })
    expect(mocks.createOrganizationFolder).toHaveBeenCalledWith(
      expect.objectContaining({ spaceId: 'home', name: 'Finances', order: 2 }),
    )

    mocks.createOrganizationList.mockResolvedValue(
      list('n', 'Nouvelle', { spaceId: 'home', folderId: 'achats', order: 3 }),
    )
    await workspace.createList(
      { spaceId: 'home', folderId: 'achats' },
      { name: 'Nouvelle', description: '', icon: '', color: '' },
    )
    expect(mocks.createOrganizationList).toHaveBeenCalledWith(
      expect.objectContaining({ spaceId: 'home', folderId: 'achats', order: 3 }),
    )
    expect(workspace.tree.value[0]!.folders[0]!.lists.map((entry) => entry.id)).toEqual([
      'a',
      'b',
      'n',
    ])
  })

  it('crée une liste à la racine d’un espace sans envoyer de dossier', async () => {
    const workspace = useWorkspace()
    mocks.createOrganizationList.mockResolvedValue(
      list('r', 'Racine', { spaceId: 'dev', order: 1 }),
    )
    await workspace.createList(
      { spaceId: 'dev' },
      { name: 'Racine', description: '', icon: '', color: '' },
    )
    const body = mocks.createOrganizationList.mock.calls[0]![0]
    expect('folderId' in body).toBe(false)
    expect(body.order).toBe(1)
  })

  it('modifie un espace, un dossier et une liste avec leur version', async () => {
    const workspace = useWorkspace()
    mocks.saveOrganizationSpace.mockResolvedValue({ ...space('home', 'Ma maison', 1), version: 2 })
    await workspace.saveSpace(workspace.spaces.value[0]!, {
      name: 'Ma maison',
      description: '',
      icon: '',
      color: '',
    })
    expect(workspace.spaces.value.find((entry) => entry.id === 'home')?.name).toBe('Ma maison')

    mocks.saveOrganizationFolder.mockResolvedValue({
      ...folder('achats', 'home', 'Courses', 1),
      version: 2,
    })
    await workspace.saveFolder(workspace.folders.value[0]!, {
      name: 'Courses',
      icon: '',
      color: '',
    })
    expect(workspace.folders.value[0]!.name).toBe('Courses')

    mocks.saveOrganizationList.mockResolvedValue(
      list('c', 'Courses du mois', { spaceId: 'home', version: 2 }),
    )
    await workspace.saveList(
      workspace.lists.value.find((entry) => entry.id === 'c')!,
      {
        name: 'Courses du mois',
        description: '',
        icon: '',
        color: '',
      },
    )
    expect(workspace.lists.value.find((entry) => entry.id === 'c')?.name).toBe('Courses du mois')
  })

  it('monte un espace en renumérotant ses voisins', async () => {
    const workspace = useWorkspace()
    await workspace.shift('space', { id: 'dev' }, -1)
    expect(mocks.reorderOrganizationHierarchy).toHaveBeenCalledTimes(1)
    expect(mocks.reorderOrganizationHierarchy).toHaveBeenCalledWith('space', [
      { id: 'dev', version: 1, order: 1 },
      { id: 'home', version: 1, order: 2 },
    ])
    expect(workspace.spaces.value.map((entry) => entry.version)).toEqual([2, 2])
    expect(workspace.tree.value.map((node) => node.name)).toEqual(['Dev', 'Maison'])
  })

  it('descend une liste par déplacement dans son dossier, sans changer d’emplacement', async () => {
    const workspace = useWorkspace()
    await workspace.shift('list', { id: 'a' }, 1)
    expect(mocks.reorderOrganizationHierarchy).toHaveBeenCalledTimes(1)
    expect(mocks.reorderOrganizationHierarchy).toHaveBeenCalledWith('list', [
      { id: 'b', version: 1, order: 1 },
      { id: 'a', version: 1, order: 2 },
    ])
    expect(workspace.tree.value[0]!.folders[0]!.lists.map((entry) => entry.id)).toEqual(['b', 'a'])
  })

  it('indique si un nœud peut monter ou descendre', () => {
    const workspace = useWorkspace()
    expect(workspace.canShift('space', { id: 'home' }, -1)).toBe(false)
    expect(workspace.canShift('space', { id: 'home' }, 1)).toBe(true)
    expect(workspace.canShift('list', { id: 'c' }, 1)).toBe(false)
  })

  it('déplace une liste en fin de sa destination', async () => {
    const workspace = useWorkspace()
    mocks.moveOrganizationList.mockImplementation(
      (entity: OrganizationList, place: { spaceId: string; order: number }) =>
        Promise.resolve({
          ...entity,
          spaceId: place.spaceId,
          folderId: undefined,
          order: place.order,
          version: 2,
        }),
    )
    const moved = await workspace.moveList(
      workspace.lists.value.find((entry) => entry.id === 'a')!,
      {
        key: 'dev',
        label: 'Dev',
        spaceId: 'dev',
        folderId: '',
      },
    )
    expect(mocks.moveOrganizationList).toHaveBeenCalledWith(expect.anything(), {
      spaceId: 'dev',
      order: 1,
    })
    expect(moved?.spaceId).toBe('dev')
    expect(workspace.tree.value[1]!.lists.map((entry) => entry.id)).toEqual(['a'])
  })

  it('déplace un dossier par une seule mutation serveur puis recharge ses listes', async () => {
    const workspace = useWorkspace()
    const movedFolder = folder('achats', 'dev', 'Achats', 1)
    movedFolder.version = 2
    mocks.moveOrganizationFolder.mockResolvedValue(movedFolder)
    mocks.listOrganizationFolders.mockResolvedValue([movedFolder])
    mocks.listOrganizationLists.mockResolvedValue([
      list('a', 'Achats', { spaceId: 'dev', folderId: 'achats', order: 1 }),
      list('b', 'Devis', { spaceId: 'dev', folderId: 'achats', order: 2 }),
      list('c', 'Courses', { spaceId: 'home', order: 1 }),
    ])
    await workspace.moveFolder(workspace.folders.value[0]!, 'dev')

    expect(mocks.moveOrganizationFolder).toHaveBeenCalledOnce()
    expect(mocks.moveOrganizationList).not.toHaveBeenCalled()
    expect(workspace.tree.value[1]!.folders[0]!.lists.map((entry) => entry.id)).toEqual(['a', 'b'])
  })

  it('archive et retire le nœud de l’arbre', async () => {
    const workspace = useWorkspace()
    mocks.archiveOrganizationList.mockResolvedValue({})
    expect(await workspace.archive('list', { id: 'c' })).toBe(true)
    expect(workspace.lists.value.some((entry) => entry.id === 'c')).toBe(false)

    mocks.archiveOrganizationSpace.mockResolvedValue({
      ...space('dev', 'Dev', 2),
      archivedAt: '2026-01-01T00:00:00Z',
      version: 2,
    })
    await workspace.archive('space', { id: 'dev' })
    expect(workspace.tree.value.map((node) => node.name)).toEqual(['Maison'])

    mocks.archiveOrganizationFolder.mockResolvedValue({
      ...folder('achats', 'home', 'Achats', 1),
      archivedAt: '2026-01-01T00:00:00Z',
      version: 2,
    })
    await workspace.archive('folder', { id: 'achats' })
    expect(workspace.folders.value[0]?.archivedAt).toBeTruthy()
    expect(workspace.tree.value[0]?.folders).toEqual([])
  })

  it('recharge l’arbre sur conflit de version au lieu d’écraser', async () => {
    const workspace = useWorkspace()
    mocks.saveOrganizationSpace.mockRejectedValue(new ApiError('conflit', 409))
    mocks.listOrganizationSpaces.mockResolvedValue([space('home', 'Renommée ailleurs', 5)])
    const result = await workspace.saveSpace(workspace.spaces.value[0]!, {
      name: 'Local',
      description: '',
      icon: '',
      color: '',
    })
    expect(result).toBeUndefined()
    expect(workspace.notice.value).toContain('modifiés ailleurs')
    expect(workspace.tree.value[0]!.name).toBe('Renommée ailleurs')
  })

  it('affiche un message précis par opération en cas d’échec', async () => {
    const workspace = useWorkspace()
    mocks.createOrganizationSpace.mockRejectedValue(new ApiError('boom', 500))
    await workspace.createSpace({ name: 'X', description: '', icon: '', color: '' })
    expect(workspace.notice.value).toBe('Impossible de créer cet espace.')
    mocks.archiveOrganizationList.mockRejectedValue(new ApiError('boom', 500))
    await workspace.archive('list', { id: 'c' })
    expect(workspace.notice.value).toBe('Impossible d’archiver cet élément.')
    expect(workspace.busy.value).toBe(false)
  })

  it('se recharge quand les commandes d’une liste changent', async () => {
    mocks.listOrganizationSpaces.mockClear()
    window.dispatchEvent(new Event('girdra:productivity-commands-changed'))
    await vi.waitFor(() => expect(mocks.listOrganizationSpaces).toHaveBeenCalled())
  })
})
