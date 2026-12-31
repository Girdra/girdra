import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { TaskType } from '@/lib/api'
import { resetTaskTypesForTests, useTaskTypes } from './useTaskTypes'

const mocks = vi.hoisted(() => ({
  listTaskTypes: vi.fn(),
  createTaskType: vi.fn(),
  saveTaskType: vi.fn(),
  archiveTaskType: vi.fn(),
  replaceBaseTaskType: vi.fn(),
  retireTaskType: vi.fn(),
  restoreTaskType: vi.fn(),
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

const type = (name: string, order: number, extra: Partial<TaskType> = {}): TaskType => ({
  id: name,
  name,
  singularName: name,
  pluralName: `${name}s`,
  icon: '',
  color: '',
  description: '',
  order,
  statuses: [],
  fields: [],
  defaultForLists: false,
  active: true,
  version: 1,
  ...extra,
})

beforeEach(() => {
  resetTaskTypesForTests()
  for (const mock of Object.values(mocks)) mock.mockReset()
})

describe('useTaskTypes', () => {
  it('charge une seule fois et trie par ordre', async () => {
    mocks.listTaskTypes.mockResolvedValue([
      type('Bug', 2),
      type('Tâche', 1),
      type('Ancien', 3, { archivedAt: 'x' }),
    ])
    const types = useTaskTypes()
    await Promise.all([types.load(), types.load()])
    await types.load()
    expect(mocks.listTaskTypes).toHaveBeenCalledTimes(1)
    expect(types.active.value.map((entry) => entry.name)).toEqual(['Tâche', 'Bug'])
    expect(types.archived.value.map((entry) => entry.name)).toEqual(['Ancien'])
  })

  it('normalise les tableaux incomplets de la réponse API en tableaux vides', async () => {
    mocks.listTaskTypes.mockResolvedValue([
      type('Bug', 1, {
        statuses: null as unknown as string[],
        fields: 'Sévérité' as unknown as string[],
      }),
      {
        ...type('Tâche', 2),
        statuses: undefined,
        fields: undefined,
      } as unknown as TaskType,
    ])
    const types = useTaskTypes()

    await types.load()

    expect(
      types.all.value.map(({ name, statuses, fields }) => ({ name, statuses, fields })),
    ).toEqual([
      { name: 'Bug', statuses: [], fields: [] },
      { name: 'Tâche', statuses: [], fields: [] },
    ])
  })

  it('exclut des types utilisables un type désactivé ou archivé', async () => {
    mocks.listTaskTypes.mockResolvedValue([type('Bug', 1, { active: false }), type('Tâche', 2)])
    const types = useTaskTypes()
    await types.load()
    expect(types.active.value.map((entry) => entry.name)).toEqual(['Tâche'])
    expect(types.configured.value).toHaveLength(2)
  })

  it('signale un chargement impossible', async () => {
    mocks.listTaskTypes.mockRejectedValue(new Error('offline'))
    const types = useTaskTypes()
    await types.load()
    expect(types.error.value).toBe('Impossible de charger les types de tâches.')
    expect(types.loaded.value).toBe(false)
  })

  it('crée, modifie, archive et restaure en mettant à jour l’état', async () => {
    mocks.listTaskTypes.mockResolvedValue([])
    const types = useTaskTypes()
    await types.load()
    mocks.createTaskType.mockResolvedValue(type('Bug', 1))
    const created = await types.create({ name: 'Bug' })
    expect(created?.name).toBe('Bug')
    expect(mocks.createTaskType).toHaveBeenCalledWith({ order: 1, name: 'Bug' })
    mocks.saveTaskType.mockResolvedValue(type('Bug', 1, { color: 'red', version: 2 }))
    await types.save(created!, { color: 'red' })
    expect(types.all.value[0]!.color).toBe('red')
    mocks.archiveTaskType.mockResolvedValue(type('Bug', 1, { archivedAt: 'x', version: 3 }))
    await types.archive(types.all.value[0]!)
    expect(types.active.value).toEqual([])
    mocks.restoreTaskType.mockResolvedValue(type('Bug', 1, { version: 4 }))
    await types.restore(types.all.value[0]!)
    expect(types.active.value).toHaveLength(1)
  })

  it('retire un type et transfère son choix par défaut au type cible', async () => {
    const source = type('Bug', 1, { defaultForLists: true, version: 3 })
    const target = type('Tâche', 2, { version: 5 })
    const retiredType = {
      ...source,
      archivedAt: '2026-12-23T00:00:00Z',
      version: 4,
      defaultForLists: false,
    }
    const transferredTarget = { ...target, defaultForLists: true, version: 6 }
    mocks.listTaskTypes
      .mockResolvedValueOnce([source, target])
      .mockResolvedValueOnce([retiredType, transferredTarget])
    mocks.retireTaskType.mockResolvedValue(retiredType)
    const types = useTaskTypes()
    await types.load()

    const retired = await types.retire(source, target.id)

    expect(mocks.retireTaskType).toHaveBeenCalledWith(source, target.id)
    expect(retired?.archivedAt).toBeTruthy()
    expect(types.all.value.find((entry) => entry.id === source.id)?.defaultForLists).toBe(false)
    expect(types.all.value.find((entry) => entry.id === target.id)).toMatchObject({
      defaultForLists: true,
      version: 6,
    })
  })

  it('remplace la valeur de base par le type actif cible et recharge les types', async () => {
    const target = type('Bug', 1, { version: 5 })
    const mappedTarget = { ...target, defaultForLists: true, version: 6 }
    mocks.listTaskTypes.mockResolvedValueOnce([target]).mockResolvedValueOnce([mappedTarget])
    mocks.replaceBaseTaskType.mockResolvedValue(mappedTarget)
    const types = useTaskTypes()
    await types.load()

    const mapped = await types.replaceBaseTaskType(target.id)

    expect(mocks.replaceBaseTaskType).toHaveBeenCalledWith(target)
    expect(mapped).toMatchObject({ name: 'Bug', defaultForLists: true, version: 6 })
    expect(types.all.value[0]).toMatchObject({ defaultForLists: true, version: 6 })
  })

  it('relit la liste sur un conflit de version', async () => {
    mocks.listTaskTypes
      .mockResolvedValueOnce([type('Bug', 1)])
      .mockResolvedValueOnce([type('Bug', 1, { version: 5 })])
    const types = useTaskTypes()
    await types.load()
    mocks.saveTaskType.mockRejectedValue(new ApiError('conflit', 409))
    expect(await types.save(types.all.value[0]!, { color: 'red' })).toBeUndefined()
    expect(types.notice.value).toContain('modifiés ailleurs')
    expect(types.all.value[0]!.version).toBe(5)
  })

  it('affiche le motif d’un refus de validation', async () => {
    mocks.listTaskTypes.mockResolvedValue([])
    const types = useTaskTypes()
    await types.load()
    mocks.createTaskType.mockRejectedValue(new ApiError('Le nom est obligatoire.', 422))
    await types.create({ name: ' ' })
    expect(types.notice.value).toBe('Le nom est obligatoire.')
  })

  it('échange l’ordre de deux types voisins', async () => {
    mocks.listTaskTypes.mockResolvedValue([type('A', 1), type('B', 2)])
    const types = useTaskTypes()
    await types.load()
    mocks.saveTaskType.mockImplementation(
      async (current: TaskType, changes: { order: number }) => ({
        ...current,
        ...changes,
        version: current.version + 1,
      }),
    )
    await types.move(types.all.value[1]!, -1)
    expect(types.configured.value.map((entry) => entry.name)).toEqual(['B', 'A'])
    await types.move(types.configured.value[0]!, -1)
    expect(mocks.saveTaskType).toHaveBeenCalledTimes(2)
  })
})
