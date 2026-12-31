import { effectScope, nextTick, reactive, ref } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import type { OrganizationField, OrganizationItem } from '@/lib/api'
import { useItemPanel } from './useItemPanel'

const { saveOrganizationItem, getOrganizationItem } = vi.hoisted(() => ({
  saveOrganizationItem: vi.fn(),
  getOrganizationItem: vi.fn(),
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
  api: { saveOrganizationItem },
  getOrganizationItem,
}))
const { ApiError } = await import('@/lib/api')

const item = (id: string, extra: Partial<OrganizationItem> = {}): OrganizationItem => ({
  id,
  listId: 'l1',
  type: 'task',
  title: `Titre ${id}`,
  description: '',
  status: 'À faire',
  order: 1,
  version: 1,
  ...extra,
})

let scope = effectScope()
function setup(initial: OrganizationItem[] = [item('a'), item('b', { parentId: 'a' })]) {
  const items = ref<Record<string, OrganizationItem[]>>({ l1: initial })
  const route = reactive({ query: {} as Record<string, string> })
  const replace = vi.fn(async ({ query }: { query: Record<string, string> }) => {
    route.query = Object.fromEntries(
      Object.entries(query).filter(([, value]) => value !== undefined),
    )
  })
  const reload = vi.fn(async () => undefined)
  const panel = scope.run(() =>
    useItemPanel({
      route: route as never,
      router: { replace } as never,
      items,
      selectedItemId: ref(''),
      selectedListId: ref('l1'),
      reload,
    }),
  )!
  return { panel, items, route, replace, reload }
}

beforeEach(() => {
  vi.useFakeTimers()
  saveOrganizationItem.mockReset().mockImplementation(async (current, changes) => ({
    ...current,
    ...changes,
    version: current.version + 1,
  }))
  getOrganizationItem.mockReset()
  scope = effectScope()
})
afterEach(() => {
  scope.stop()
  vi.useRealTimers()
})

describe('useItemPanel — enregistrement automatique', () => {
  it('hydrates a partial snapshot item from REST before opening its details', async () => {
    const partial = item('a', { syncSnapshotPartial: true })
    const complete = item('a', { description: 'Description lue par REST' })
    getOrganizationItem.mockResolvedValue(complete)
    const { panel, items } = setup([partial])

    await panel.openItem(partial)

    expect(getOrganizationItem).toHaveBeenCalledWith('a')
    expect(panel.draft.value?.description).toBe('Description lue par REST')
    expect(items.value.l1![0]!.syncSnapshotPartial).toBeUndefined()
  })

  it('ouvre la fiche tout de suite, puis y fond la description lue par REST', async () => {
    const partial = item('a', { syncSnapshotPartial: true })
    let resolveItem!: (value: OrganizationItem) => void
    getOrganizationItem.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveItem = resolve
        }),
    )
    const { panel } = setup([partial])

    const opening = panel.openItem(partial)

    expect(panel.draft.value?.id).toBe('a')
    expect(panel.draft.value?.syncSnapshotPartial).toBe(true)
    resolveItem(item('a', { description: 'Lue après coup' }))
    await opening

    expect(panel.draft.value?.description).toBe('Lue après coup')
    expect(panel.draft.value?.syncSnapshotPartial).toBeUndefined()
    expect(panel.dirty.value).toBe(false)
  })

  it('n’envoie pas la description d’une fiche encore partielle', async () => {
    const partial = item('a', { syncSnapshotPartial: true })
    getOrganizationItem.mockRejectedValue(new Error('hors ligne'))
    const { panel } = setup([partial])

    await panel.openItem(partial)
    panel.draft.value!.title = 'Renommée'
    await nextTick()
    await vi.advanceTimersByTimeAsync(700)

    const changes = saveOrganizationItem.mock.calls[0]![1] as Record<string, unknown>
    expect(changes).toMatchObject({ title: 'Renommée' })
    expect(changes).not.toHaveProperty('description')
  })

  it('does not reopen a closed panel when partial-item hydration resolves late', async () => {
    const partial = item('a', { syncSnapshotPartial: true })
    const complete = item('a', { description: 'Description lue par REST' })
    let resolveItem!: (value: OrganizationItem) => void
    getOrganizationItem.mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveItem = resolve
        }),
    )
    const { panel } = setup([partial])

    const opening = panel.openItem(partial)
    await panel.closeItem()
    resolveItem(complete)
    await opening

    expect(panel.isOpen.value).toBe(false)
  })

  it('enregistre après une courte pause, sans fermer, et le dit', async () => {
    const { panel, items } = setup()
    panel.openItem(items.value.l1![0]!)
    expect(panel.dirty.value).toBe(false)
    panel.draft.value!.title = 'Nouveau titre'
    await nextTick()
    expect(panel.dirty.value).toBe(true)
    expect(saveOrganizationItem).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(700)
    expect(saveOrganizationItem).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'a' }),
      expect.objectContaining({ title: 'Nouveau titre' }),
    )
    expect(panel.state.value).toBe('saved')
    expect(panel.isOpen.value).toBe(true)
    expect(panel.dirty.value).toBe(false)
    expect(items.value.l1![0]!.title).toBe('Nouveau titre')
    expect(panel.draft.value!.version).toBe(2)
  })

  it('regroupe plusieurs frappes en un seul enregistrement', async () => {
    const { panel, items } = setup()
    panel.openItem(items.value.l1![0]!)
    for (const title of ['N', 'No', 'Nou']) {
      panel.draft.value!.title = title
      await nextTick()
      await vi.advanceTimersByTimeAsync(300)
    }
    await vi.advanceTimersByTimeAsync(700)
    expect(saveOrganizationItem).toHaveBeenCalledTimes(1)
    expect(saveOrganizationItem.mock.calls[0]![1].title).toBe('Nou')
  })

  it('refuse un titre vide sans appeler le serveur', async () => {
    const { panel, items } = setup()
    panel.openItem(items.value.l1![0]!)
    panel.draft.value!.title = '   '
    await nextTick()
    await vi.advanceTimersByTimeAsync(700)
    expect(saveOrganizationItem).not.toHaveBeenCalled()
    expect(panel.state.value).toBe('error')
    expect(panel.error.value).toBe('Le titre est obligatoire.')
  })

  it('enregistre les champs personnalisés saisis en texte', async () => {
    const { panel, items } = setup()
    panel.openItem(items.value.l1![0]!)
    panel.setField({ id: 'f', type: 'amount' } as OrganizationField, '12,50')
    await nextTick()
    await vi.advanceTimersByTimeAsync(700)
    expect(saveOrganizationItem.mock.calls[0]![1].fields).toEqual({
      f: { type: 'amount', amount: 1250 },
    })
  })

  it('enregistre le choix de masquer les badges de Pull Request', async () => {
    const { panel, items } = setup()
    panel.openItem(items.value.l1![0]!)
    expect(panel.draft.value!.showPullRequestBadge).toBeUndefined()
    panel.draft.value!.showPullRequestBadge = false
    await nextTick()
    await vi.advanceTimersByTimeAsync(700)
    expect(saveOrganizationItem.mock.calls[0]![1].showPullRequestBadge).toBe(false)
  })

  it('enregistre ce qui attend avant de fermer', async () => {
    const { panel, items, route } = setup()
    panel.openItem(items.value.l1![0]!)
    panel.draft.value!.description = 'Détails'
    await nextTick()
    await panel.closeItem()
    expect(saveOrganizationItem).toHaveBeenCalledOnce()
    expect(panel.isOpen.value).toBe(false)
    expect(route.query.item).toBeUndefined()
  })

  it('enregistre l’élément quitté quand on passe au suivant', async () => {
    const { panel, items } = setup()
    panel.openItem(items.value.l1![0]!)
    panel.draft.value!.title = 'Modifié'
    await nextTick()
    panel.openItem(items.value.l1![1]!)
    await vi.advanceTimersByTimeAsync(0)
    expect(saveOrganizationItem).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'a' }),
      expect.objectContaining({ title: 'Modifié' }),
    )
    expect(panel.draft.value!.id).toBe('b')
    expect(panel.draft.value!.title).toBe('Titre b')
  })

  it('garde les modifications faites pendant l’envoi', async () => {
    const { panel, items } = setup()
    let release: (value: OrganizationItem) => void = () => undefined
    saveOrganizationItem.mockImplementationOnce(
      (current) =>
        new Promise(
          (resolve) => (release = (saved) => resolve({ ...saved, version: current.version + 1 })),
        ),
    )
    panel.openItem(items.value.l1![0]!)
    panel.draft.value!.title = 'Premier'
    await nextTick()
    await vi.advanceTimersByTimeAsync(700)
    panel.draft.value!.description = 'Ajouté pendant l’envoi'
    release({ ...items.value.l1![0]!, title: 'Premier' })
    await vi.advanceTimersByTimeAsync(0)
    expect(panel.draft.value!.description).toBe('Ajouté pendant l’envoi')
    expect(panel.draft.value!.version).toBe(2)
    await vi.advanceTimersByTimeAsync(700)
    expect(saveOrganizationItem).toHaveBeenCalledTimes(2)
  })
})

describe('useItemPanel — conflit et erreur', () => {
  it('fait gagner la valeur serveur en cas de conflit sur le même champ', async () => {
    saveOrganizationItem.mockRejectedValueOnce(new ApiError('conflit', 409))
    const { panel, items, reload } = setup()
    reload.mockImplementation(async () => {
      items.value = {
        l1: [
          item('a', { title: 'Version serveur', description: 'Distante', version: 2 }),
          item('b'),
        ],
      }
    })
    panel.openItem(items.value.l1![0]!)
    panel.draft.value!.title = 'Mon brouillon'
    await nextTick()
    await vi.advanceTimersByTimeAsync(700)
    expect(panel.state.value).toBe('idle')
    expect(panel.draft.value).toMatchObject({
      title: 'Version serveur',
      description: 'Distante',
      version: 2,
    })
    expect(saveOrganizationItem).toHaveBeenCalledTimes(1)
  })

  it('rebascule une modification non conflictuelle après un 409 avec la version courante', async () => {
    saveOrganizationItem.mockRejectedValueOnce(new ApiError('conflit', 409))
    const { panel, items, reload } = setup()
    reload.mockImplementation(async () => {
      items.value = {
        l1: [item('a', { description: 'Description distante', version: 2 }), item('b')],
      }
    })
    panel.openItem(items.value.l1![0]!)
    panel.draft.value!.title = 'Titre local'
    await nextTick()
    await vi.advanceTimersByTimeAsync(700)
    expect(saveOrganizationItem).toHaveBeenCalledTimes(2)
    expect(saveOrganizationItem).toHaveBeenLastCalledWith(
      expect.objectContaining({ version: 2, description: 'Description distante' }),
      expect.objectContaining({ title: 'Titre local' }),
    )
    expect(panel.state.value).toBe('saved')
  })

  it('rebase une modification locale sur un champ distant différent', async () => {
    const { panel, items } = setup()
    panel.openItem(items.value.l1![0]!)
    panel.draft.value!.title = 'Titre local'
    await nextTick()
    items.value.l1![0] = item('a', { description: 'Description distante', version: 2 })
    panel.refresh()
    expect(panel.draft.value).toMatchObject({
      title: 'Titre local',
      description: 'Description distante',
      version: 2,
    })
    expect(panel.dirty.value).toBe(true)
    await vi.advanceTimersByTimeAsync(700)
    expect(saveOrganizationItem).toHaveBeenLastCalledWith(
      expect.objectContaining({ version: 2, description: 'Description distante' }),
      expect.objectContaining({ title: 'Titre local' }),
    )
  })

  it('la version serveur remplace une édition locale concurrente du même champ', async () => {
    const { panel, items } = setup()
    panel.openItem(items.value.l1![0]!)
    panel.draft.value!.title = 'Titre local obsolète'
    await nextTick()
    items.value.l1![0] = item('a', { title: 'Titre serveur', version: 2 })
    panel.refresh()
    expect(panel.draft.value!.title).toBe('Titre serveur')
    expect(panel.dirty.value).toBe(false)
  })

  it('ignore une réponse de sauvegarde plus ancienne que la version déjà affichée', async () => {
    const { panel, items } = setup()
    let release: (value: OrganizationItem) => void = () => undefined
    saveOrganizationItem.mockImplementationOnce(() => new Promise((resolve) => (release = resolve)))
    panel.openItem(items.value.l1![0]!)
    panel.draft.value!.title = 'Titre sauvegardé'
    await nextTick()
    await vi.advanceTimersByTimeAsync(700)
    items.value.l1![0] = item('a', { title: 'Version récente', version: 4 })
    release(item('a', { title: 'Réponse tardive', version: 2 }))
    await vi.advanceTimersByTimeAsync(0)
    expect(items.value.l1![0]).toMatchObject({ title: 'Version récente', version: 4 })
    expect(panel.draft.value).toMatchObject({ title: 'Version récente', version: 4 })
  })

  it('signale une erreur réseau sans perdre la saisie', async () => {
    saveOrganizationItem.mockRejectedValueOnce(new Error('offline'))
    const { panel, items } = setup()
    panel.openItem(items.value.l1![0]!)
    panel.draft.value!.title = 'Hors ligne'
    await nextTick()
    await vi.advanceTimersByTimeAsync(700)
    expect(panel.state.value).toBe('error')
    expect(panel.error.value).toContain('Impossible d’enregistrer')
    expect(panel.draft.value!.title).toBe('Hors ligne')
    expect(panel.dirty.value).toBe(true)
  })

  it('reprend une seule fois à la reconnexion sans annoncer un succès hors ligne', async () => {
    saveOrganizationItem.mockRejectedValueOnce(new Error('offline'))
    const { panel, items, reload } = setup()
    panel.openItem(items.value.l1![0]!)
    panel.draft.value!.title = 'À synchroniser'
    await nextTick()
    await vi.advanceTimersByTimeAsync(700)
    expect(panel.state.value).toBe('error')
    expect(panel.dirty.value).toBe(true)
    window.dispatchEvent(new Event('online'))
    await vi.advanceTimersByTimeAsync(700)
    expect(reload).toHaveBeenCalledOnce()
    expect(saveOrganizationItem).toHaveBeenCalledTimes(2)
    expect(panel.state.value).toBe('saved')
  })
})

describe('useItemPanel — hiérarchie et adresse', () => {
  it('expose le parent et les enfants de l’élément ouvert', () => {
    const { panel, items } = setup([
      item('a'),
      item('b', { parentId: 'a' }),
      item('c', { parentId: 'a' }),
    ])
    panel.openItem(items.value.l1![0]!)
    expect(panel.children.value.map((entry) => entry.id)).toEqual(['b', 'c'])
    panel.openItem(items.value.l1![1]!)
    expect(panel.parent.value?.id).toBe('a')
    expect(panel.children.value).toEqual([])
  })

  it('reflète l’élément ouvert dans l’adresse et suit ?item=', async () => {
    const { panel, items, route, replace } = setup()
    panel.openItem(items.value.l1![0]!)
    expect(replace).toHaveBeenCalledWith({ query: { item: 'a' } })
    route.query = { item: 'b' }
    await nextTick()
    expect(panel.draft.value!.id).toBe('b')
    route.query = {}
    await nextTick()
    expect(panel.isOpen.value).toBe(false)
  })
})
