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
  it('loads only once and sorts by order', async () => {
    mocks.listTaskTypes.mockResolvedValue([
      type('Bug', 2),
      type('Task', 1),
      type('Old', 3, { archivedAt: 'x' }),
    ])
    const types = useTaskTypes()
    await Promise.all([types.load(), types.load()])
    await types.load()
    expect(mocks.listTaskTypes).toHaveBeenCalledTimes(1)
    expect(types.active.value.map((entry) => entry.name)).toEqual(['Task', 'Bug'])
    expect(types.archived.value.map((entry) => entry.name)).toEqual(['Old'])
  })

  it('turns the incomplete arrays of the API answer into empty arrays', async () => {
    mocks.listTaskTypes.mockResolvedValue([
      type('Bug', 1, {
        statuses: null as unknown as string[],
        fields: 'Severity' as unknown as string[],
      }),
      {
        ...type('Task', 2),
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
      { name: 'Task', statuses: [], fields: [] },
    ])
  })

  it('leaves a disabled or archived type out of the usable types', async () => {
    mocks.listTaskTypes.mockResolvedValue([type('Bug', 1, { active: false }), type('Task', 2)])
    const types = useTaskTypes()
    await types.load()
    expect(types.active.value.map((entry) => entry.name)).toEqual(['Task'])
    expect(types.configured.value).toHaveLength(2)
  })

  it('reports a failed loading', async () => {
    mocks.listTaskTypes.mockRejectedValue(new Error('offline'))
    const types = useTaskTypes()
    await types.load()
    expect(types.error.value).toBe('Could not load the item types.')
    expect(types.loaded.value).toBe(false)
  })

  it('creates, edits, archives and restores while updating the state', async () => {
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

  it('retires a type and moves its default choice to the target type', async () => {
    const source = type('Bug', 1, { defaultForLists: true, version: 3 })
    const target = type('Task', 2, { version: 5 })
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

  it('replaces the base value by the active target type and reloads the types', async () => {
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

  it('reads the list again on a version conflict', async () => {
    mocks.listTaskTypes
      .mockResolvedValueOnce([type('Bug', 1)])
      .mockResolvedValueOnce([type('Bug', 1, { version: 5 })])
    const types = useTaskTypes()
    await types.load()
    mocks.saveTaskType.mockRejectedValue(new ApiError('conflit', 409))
    expect(await types.save(types.all.value[0]!, { color: 'red' })).toBeUndefined()
    expect(types.notice.value).toContain('changed elsewhere')
    expect(types.all.value[0]!.version).toBe(5)
  })

  it('shows the reason of a validation refusal', async () => {
    mocks.listTaskTypes.mockResolvedValue([])
    const types = useTaskTypes()
    await types.load()
    mocks.createTaskType.mockRejectedValue(new ApiError('The name is required.', 422))
    await types.create({ name: ' ' })
    expect(types.notice.value).toBe('The name is required.')
  })

  it('swaps the order of two neighbouring types', async () => {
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
