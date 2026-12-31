import { ref } from 'vue'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, type ListStatus, type OrganizationItem } from '@/lib/api'
import { useItemActions } from './useItemActions'

const {
  saveOrganizationItem,
  createOrganizationItem,
  archiveOrganizationItem,
  restoreOrganizationItem,
  setOrganizationItemParent,
  bulkUpdateOrganizationItems,
} = vi.hoisted(() => ({
  saveOrganizationItem: vi.fn(),
  createOrganizationItem: vi.fn(),
  archiveOrganizationItem: vi.fn(),
  restoreOrganizationItem: vi.fn(),
  setOrganizationItemParent: vi.fn(),
  bulkUpdateOrganizationItems: vi.fn(),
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
  api: {
    saveOrganizationItem,
    createOrganizationItem,
    archiveOrganizationItem,
    restoreOrganizationItem,
    setOrganizationItemParent,
    bulkUpdateOrganizationItems,
  },
}))

const statuses: ListStatus[] = [
  { id: '1', name: 'À faire', group: 'active' },
  { id: '2', name: 'En cours', group: 'active' },
  { id: '3', name: 'Terminé', group: 'done' },
]
const item = (id: string, status: string, order: number): OrganizationItem => ({
  id,
  listId: 'l1',
  type: 'task',
  title: `Titre ${id}`,
  description: '',
  status,
  order,
  version: 1,
})

function setup(initial: OrganizationItem[]) {
  const items = ref<Record<string, OrganizationItem[]>>({ l1: initial })
  const reload = vi.fn().mockResolvedValue(undefined)
  const actions = useItemActions({ items, statuses: () => statuses, reload })
  return { items, reload, actions }
}

describe('useItemActions', () => {
  beforeEach(() => {
    saveOrganizationItem.mockReset()
    createOrganizationItem.mockReset()
    bulkUpdateOrganizationItems.mockReset()
    // The server omits empty dates instead of sending null.
    saveOrganizationItem.mockImplementation(async (current, changes) =>
      Object.fromEntries(
        Object.entries({ ...current, ...changes, version: current.version + 1 }).filter(
          ([, value]) => value !== null,
        ),
      ),
    )
    bulkUpdateOrganizationItems.mockImplementation(
      async (_listId: string, targets: Array<{ id: string; version: number; order?: number }>) => ({
        items: targets.map((target) => ({
          id: target.id,
          version: target.version + 1,
          order: target.order ?? 0,
          completedAt: null,
        })),
      }),
    )
  })

  it('change le statut tout de suite et termine l’élément dans un statut terminé', async () => {
    const { items, actions } = setup([item('a', 'À faire', 1024)])
    const pending = actions.setStatus(items.value.l1![0]!, 'Terminé')
    expect(items.value.l1![0]!.status).toBe('Terminé')
    expect(items.value.l1![0]!.localWritePending).toBe(true)
    await pending
    expect(saveOrganizationItem).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'a' }),
      expect.objectContaining({ status: 'Terminé', completedAt: expect.any(String) }),
    )
    expect(items.value.l1![0]!.completedAt).toBeTruthy()
    expect(items.value.l1![0]!.version).toBe(2)
    expect(items.value.l1![0]!.localWritePending).toBeUndefined()
  })

  it('retire l’optimisme avant de réconcilier un conflit de version', async () => {
    const { items, actions, reload } = setup([item('a', 'À faire', 1024)])
    reload.mockImplementation(async () => {
      items.value = { ...items.value, l1: [item('a', 'À faire', 1024)] }
    })
    saveOrganizationItem.mockRejectedValueOnce(new ApiError('version périmée', 409))

    await actions.setStatus(items.value.l1![0]!, 'En cours')

    expect(reload).toHaveBeenCalledOnce()
    expect(items.value.l1![0]!.status).toBe('À faire')
    expect(items.value.l1![0]!.localWritePending).toBeUndefined()
  })

  it('rouvre un élément terminé qui revient dans un statut actif', async () => {
    const done = { ...item('a', 'Terminé', 1024), completedAt: '2026-10-01T00:00:00Z' }
    const { items, actions } = setup([done])
    await actions.setStatus(done, 'En cours')
    expect(saveOrganizationItem).toHaveBeenCalledWith(
      done,
      expect.objectContaining({ status: 'En cours', completedAt: null }),
    )
    expect(items.value.l1![0]!.completedAt).toBeUndefined()
  })

  it('ne touche pas aux éléments rattachés à une ressource métier', async () => {
    const linked = { ...item('a', 'À faire', 1024), sourceRef: { domain: 'purchases', id: 'p1' } }
    const { actions } = setup([linked])
    await actions.setStatus(linked, 'Terminé')
    await actions.rename(linked, 'Autre')
    await actions.place(linked, 'Terminé', 0, [linked])
    expect(saveOrganizationItem).not.toHaveBeenCalled()
  })

  it('renomme sans enregistrer un titre vide ou inchangé', async () => {
    const { items, actions } = setup([item('a', 'À faire', 1024)])
    await actions.rename(items.value.l1![0]!, '   ')
    await actions.rename(items.value.l1![0]!, 'Titre a')
    expect(saveOrganizationItem).not.toHaveBeenCalled()
    await actions.rename(items.value.l1![0]!, '  Nouveau  ')
    expect(saveOrganizationItem).toHaveBeenCalledWith(
      expect.anything(),
      expect.objectContaining({ title: 'Nouveau' }),
    )
  })

  it('pose et efface l’échéance', async () => {
    const { items, actions } = setup([item('a', 'À faire', 1024)])
    await actions.setDueDay(items.value.l1![0]!, '2026-11-02')
    expect(saveOrganizationItem).toHaveBeenLastCalledWith(
      expect.anything(),
      expect.objectContaining({ dueAt: '2026-11-02T00:00:00Z' }),
    )
    await actions.setDueDay(items.value.l1![0]!, '')
    expect(saveOrganizationItem).toHaveBeenLastCalledWith(
      expect.anything(),
      expect.objectContaining({ dueAt: null }),
    )
    expect(items.value.l1![0]!.dueAt).toBeUndefined()
  })

  it('pose et efface la valeur d’un champ ajouté sans toucher aux autres', async () => {
    const withField = {
      ...item('a', 'À faire', 1024),
      fields: { f1: { type: 'text', text: 'Bois' }, f2: { type: 'number', number: 3 } },
    }
    const { items, actions } = setup([withField])
    await actions.setField(withField, 'f1', null)
    expect(saveOrganizationItem).toHaveBeenLastCalledWith(
      withField,
      expect.objectContaining({ fields: { f2: { type: 'number', number: 3 } } }),
    )
    expect(items.value.l1![0]!.fields).toEqual({ f2: { type: 'number', number: 3 } })
    await actions.setField(items.value.l1![0]!, 'f3', { type: 'checkbox', checkbox: true })
    expect(items.value.l1![0]!.fields?.f3).toEqual({ type: 'checkbox', checkbox: true })
  })

  it('range une carte entre deux voisines sans toucher aux autres', async () => {
    const a = item('a', 'En cours', 1024)
    const b = item('b', 'En cours', 2048)
    const c = item('c', 'À faire', 512)
    const { items, actions } = setup([a, b, c])
    await actions.place(c, 'En cours', 1, [a, b])
    expect(bulkUpdateOrganizationItems).toHaveBeenCalledTimes(1)
    expect(bulkUpdateOrganizationItems).toHaveBeenCalledWith(
      'l1',
      [{ id: 'c', version: 1, order: 1536 }],
      { status: 'En cours' },
    )
    expect(items.value.l1!.find((entry) => entry.id === 'c')!.status).toBe('En cours')
  })

  it('renumérote la colonne quand il ne reste plus de place entre deux rangs', async () => {
    const a = item('a', 'En cours', 10)
    const b = item('b', 'En cours', 11)
    const c = item('c', 'À faire', 500)
    const { actions } = setup([a, b, c])
    await actions.place(c, 'En cours', 1, [a, b])
    const targets = bulkUpdateOrganizationItems.mock.calls[0]![1] as Array<{
      id: string
      order?: number
    }>
    const orders = targets
      .map((target) => [target.id, target.order])
      .sort(([a], [b]) => String(a).localeCompare(String(b)))
    expect(orders).toEqual([
      ['a', 1024],
      ['b', 3072],
      ['c', 2048],
    ])
    expect(bulkUpdateOrganizationItems).toHaveBeenCalledTimes(1)
  })

  it('ne fait rien quand la carte est déposée à sa place', async () => {
    const a = item('a', 'En cours', 1024)
    const b = item('b', 'En cours', 2048)
    const { actions } = setup([a, b])
    await actions.place(b, 'En cours', 1, [a, b])
    expect(saveOrganizationItem).not.toHaveBeenCalled()
  })

  it('recharge la liste et explique un conflit de version', async () => {
    const { ApiError } = await import('@/lib/api')
    saveOrganizationItem.mockRejectedValueOnce(new ApiError('conflit', 409))
    const { items, reload, actions } = setup([item('a', 'À faire', 1024)])
    await actions.setStatus(items.value.l1![0]!, 'En cours')
    expect(reload).toHaveBeenCalled()
    expect(actions.notice.value).toContain('modifié ailleurs')
  })

  it('recharge la liste après un échec pour annuler l’affichage optimiste', async () => {
    saveOrganizationItem.mockRejectedValueOnce(new Error('réseau'))
    const { items, reload, actions } = setup([item('a', 'À faire', 1024)])
    await actions.setStatus(items.value.l1![0]!, 'En cours')
    expect(reload).toHaveBeenCalled()
    expect(actions.notice.value).toBe('Impossible de changer le statut.')
  })

  it('ajoute un élément dans la colonne choisie', async () => {
    createOrganizationItem.mockResolvedValue(item('n', 'À faire', 5000))
    const { items, actions } = setup([])
    await actions.create('l1', ' Nouveau ', 'task', 'En cours')
    expect(createOrganizationItem).toHaveBeenCalledWith('l1', 'task', 'Nouveau')
    expect(saveOrganizationItem).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'n' }),
      expect.objectContaining({ status: 'En cours' }),
    )
    expect(items.value.l1!.map((entry) => entry.id)).toEqual(['n'])
    expect(items.value.l1![0]!.status).toBe('En cours')
  })

  it('fusionne la réponse de création avec l’écho live et évite une mise à jour de statut inutile', async () => {
    const created = item('n', 'À faire', 0)
    const { items, actions } = setup([])
    createOrganizationItem.mockImplementationOnce(async () => {
      // A live reload can arrive before the create request resolves.
      items.value = { l1: [created] }
      return created
    })

    await actions.create('l1', ' Nouvelle ', 'task', 'À faire')

    expect(saveOrganizationItem).not.toHaveBeenCalled()
    expect(items.value.l1).toEqual([created])
  })
})

describe('useItemActions — actions du menu', () => {
  beforeEach(() => {
    for (const mock of [
      saveOrganizationItem,
      createOrganizationItem,
      archiveOrganizationItem,
      restoreOrganizationItem,
      setOrganizationItemParent,
      bulkUpdateOrganizationItems,
    ])
      mock.mockReset()
    saveOrganizationItem.mockImplementation(async (current, changes) => ({
      ...current,
      ...changes,
      version: current.version + 1,
    }))
  })

  it('change le type et l’assignation, sans appel quand rien ne change', async () => {
    const { items, actions } = setup([item('a', 'À faire', 1024)])
    const current = items.value.l1![0]!
    await actions.setType(current, 'task')
    await actions.setOwner(current, '')
    expect(saveOrganizationItem).not.toHaveBeenCalled()
    await actions.setType(current, 'bug')
    expect(saveOrganizationItem).toHaveBeenLastCalledWith(current, { type: 'bug' })
    await actions.setOwner(items.value.l1![0]!, 'Ada')
    expect(saveOrganizationItem).toHaveBeenLastCalledWith(expect.objectContaining({ id: 'a' }), {
      owner: 'Ada',
    })
  })

  it('applique un changement commun à la sélection avec une seule requête bulk', async () => {
    const first = { ...item('a', 'À faire', 1024), fields: { other: { type: 'text', text: 'A' } } }
    const second = {
      ...item('b', 'En cours', 2048),
      fields: { other: { type: 'text', text: 'B' } },
    }
    const { items, actions } = setup([first, second])
    bulkUpdateOrganizationItems.mockResolvedValueOnce({
      items: [
        { id: 'a', version: 2, order: 4096, completedAt: null },
        { id: 'b', version: 2, order: 5120, completedAt: null },
      ],
    })

    const success = await actions.bulkUpdate(
      [first, second],
      { type: 'bug', fields: { priority: { type: 'select', option: 'Haute' } } },
      { a: 4096, b: 5120 },
    )

    expect(success).toBe(true)
    expect(bulkUpdateOrganizationItems).toHaveBeenCalledOnce()
    expect(bulkUpdateOrganizationItems).toHaveBeenCalledWith(
      'l1',
      [
        { id: 'a', version: 1, order: 4096 },
        { id: 'b', version: 1, order: 5120 },
      ],
      { type: 'bug', fields: { priority: { type: 'select', option: 'Haute' } } },
    )
    expect(items.value.l1).toMatchObject([
      {
        id: 'a',
        type: 'bug',
        order: 4096,
        version: 2,
        fields: { other: { text: 'A' }, priority: { option: 'Haute' } },
      },
      {
        id: 'b',
        type: 'bug',
        order: 5120,
        version: 2,
        fields: { other: { text: 'B' }, priority: { option: 'Haute' } },
      },
    ])
  })

  it('pose une échéance relative au jour local', async () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date(2026, 9, 30, 12))
    const { items, actions } = setup([item('a', 'À faire', 1024)])
    await actions.setDueIn(items.value.l1![0]!, 2)
    vi.useRealTimers()
    expect(saveOrganizationItem).toHaveBeenCalledWith(
      expect.anything(),
      expect.objectContaining({ dueAt: '2026-11-01T00:00:00Z' }),
    )
  })

  it('archive logiquement : l’élément quitte la liste, puis revient si le serveur refuse', async () => {
    const { items, actions, reload } = setup([
      item('a', 'À faire', 1024),
      item('b', 'À faire', 2048),
    ])
    archiveOrganizationItem.mockResolvedValueOnce({
      ...item('a', 'À faire', 1024),
      archivedAt: 'x',
    })
    const pending = actions.archive(items.value.l1![0]!)
    expect(items.value.l1!.map((entry) => entry.id)).toEqual(['b'])
    await pending
    expect(archiveOrganizationItem).toHaveBeenCalledWith(expect.objectContaining({ id: 'a' }))

    archiveOrganizationItem.mockRejectedValueOnce(new Error('boom'))
    await actions.archive(items.value.l1![0]!)
    expect(items.value.l1!.map((entry) => entry.id)).toEqual(['b'])
    expect(actions.notice.value).toBe('Impossible d’archiver cet élément.')
    expect(reload).toHaveBeenCalled()
  })

  it('n’archive pas un élément lié à une ressource métier', async () => {
    const linked = { ...item('a', 'À faire', 1024), sourceRef: { domain: 'purchases', id: 'p1' } }
    const { actions } = setup([linked])
    await actions.archive(linked)
    expect(archiveOrganizationItem).not.toHaveBeenCalled()
  })

  it('restaure puis relit la liste', async () => {
    const { actions, reload } = setup([])
    restoreOrganizationItem.mockResolvedValueOnce(item('a', 'À faire', 1024))
    await actions.restore(item('a', 'À faire', 1024))
    expect(restoreOrganizationItem).toHaveBeenCalled()
    expect(reload).toHaveBeenCalledTimes(1)
  })

  it('duplique en copiant statut, échéance et champs', async () => {
    const original = {
      ...item('a', 'En cours', 1024),
      description: 'Détails',
      dueAt: '2026-11-02T00:00:00Z',
      fields: { f1: { type: 'text', text: 'x' } },
    }
    const { items, actions } = setup([original])
    createOrganizationItem.mockResolvedValueOnce({
      ...item('copy', 'À faire', 2048),
      title: 'Titre a (copie)',
    })
    const copy = await actions.duplicate(original)
    expect(createOrganizationItem).toHaveBeenCalledWith('l1', 'task', 'Titre a (copie)')
    expect(saveOrganizationItem).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'copy' }),
      expect.objectContaining({
        description: 'Détails',
        status: 'En cours',
        dueAt: '2026-11-02T00:00:00Z',
        fields: original.fields,
      }),
    )
    expect(copy?.id).toBe('copy')
    expect(items.value.l1!.map((entry) => entry.id)).toEqual(['a', 'copy'])
  })

  it('déplace vers une autre liste, sauf avec parent ou enfants', async () => {
    const { items, actions } = setup([
      item('a', 'À faire', 1024),
      { ...item('c', 'À faire', 2048), isParent: true },
    ])
    await actions.moveToList(items.value.l1![1]!, 'l2')
    await actions.moveToList(items.value.l1![0]!, 'l1')
    expect(saveOrganizationItem).not.toHaveBeenCalled()
    await actions.moveToList(items.value.l1![0]!, 'l2')
    expect(saveOrganizationItem).toHaveBeenCalledWith(expect.objectContaining({ id: 'a' }), {
      listId: 'l2',
    })
    expect(items.value.l1!.map((entry) => entry.id)).toEqual(['c'])
    expect(items.value.l2!.map((entry) => entry.id)).toEqual(['a'])
  })

  it('définit, change et détache le parent puis relit la liste', async () => {
    const { actions, reload } = setup([])
    setOrganizationItemParent.mockResolvedValue(item('a', 'À faire', 1024))
    await actions.setParent(item('a', 'À faire', 1024), 'p1')
    expect(setOrganizationItemParent).toHaveBeenLastCalledWith(expect.anything(), 'p1')
    await actions.setParent({ ...item('a', 'À faire', 1024), parentId: 'p1' })
    expect(setOrganizationItemParent).toHaveBeenLastCalledWith(expect.anything(), undefined)
    await actions.setParent({ ...item('a', 'À faire', 1024), parentId: 'p1' }, 'p1')
    expect(setOrganizationItemParent).toHaveBeenCalledTimes(2)
    expect(reload).toHaveBeenCalledTimes(2)
  })

  it('crée un sous-élément du même type que son parent', async () => {
    const { actions, reload } = setup([])
    createOrganizationItem.mockResolvedValueOnce(item('child', 'À faire', 1))
    await actions.createChild(item('p1', 'À faire', 1024), '  Étape  ')
    expect(createOrganizationItem).toHaveBeenCalledWith('l1', 'task', 'Étape', 'p1')
    expect(reload).toHaveBeenCalled()
  })
})
