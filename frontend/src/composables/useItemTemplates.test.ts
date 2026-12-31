import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { ItemTemplate } from '@/lib/api'
import { resetItemTemplatesForTests, useItemTemplates } from './useItemTemplates'

const mocks = vi.hoisted(() => ({
  listItemTemplates: vi.fn(),
  createItemTemplate: vi.fn(),
  saveItemTemplate: vi.fn(),
  archiveItemTemplate: vi.fn(),
  restoreItemTemplate: vi.fn(),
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

const template = (name: string, extra: Partial<ItemTemplate> = {}): ItemTemplate => ({
  id: name,
  name,
  itemType: 'task',
  description: '',
  body: '',
  defaultStatus: '',
  fields: [],
  relations: [],
  provenance: 'personal',
  version: 1,
  ...extra,
})

beforeEach(() => {
  resetItemTemplatesForTests()
  for (const mock of Object.values(mocks)) mock.mockReset()
})

describe('useItemTemplates', () => {
  it('loads only once and separates active and archived ones', async () => {
    mocks.listItemTemplates.mockResolvedValue([
      template('B'),
      template('A'),
      template('Old', { archivedAt: 'x' }),
    ])
    const templates = useItemTemplates()
    await Promise.all([templates.load(), templates.load()])
    expect(mocks.listItemTemplates).toHaveBeenCalledTimes(1)
    expect(templates.active.value.map((entry) => entry.name)).toEqual(['A', 'B'])
    expect(templates.archived.value.map((entry) => entry.name)).toEqual(['Old'])
  })

  it('duplicates by creating a separate copy without touching the original', async () => {
    mocks.listItemTemplates.mockResolvedValue([template('Visite', { description: 'Plan' })])
    mocks.createItemTemplate.mockImplementation(async (input) => template(input.name))
    const templates = useItemTemplates()
    await templates.load()
    const copy = await templates.duplicate(templates.active.value[0]!)
    expect(mocks.createItemTemplate).toHaveBeenCalledWith(
      expect.objectContaining({ name: 'Visite (copy)', description: 'Plan' }),
    )
    expect(copy?.name).toBe('Visite (copy)')
    expect(templates.all.value).toHaveLength(2)
    expect(mocks.saveItemTemplate).not.toHaveBeenCalled()
  })

  it('saves, archives and restores while updating the state', async () => {
    mocks.listItemTemplates.mockResolvedValue([template('Visite')])
    const templates = useItemTemplates()
    await templates.load()
    const current = templates.active.value[0]!
    mocks.saveItemTemplate.mockResolvedValue({ ...current, name: 'Visite 2', version: 2 })
    await templates.save(current, { name: 'Visite 2' })
    expect(templates.all.value[0]).toMatchObject({ name: 'Visite 2', version: 2 })
    mocks.archiveItemTemplate.mockResolvedValue({ ...current, archivedAt: 'x', version: 3 })
    await templates.archive(current)
    expect(templates.active.value).toHaveLength(0)
    mocks.restoreItemTemplate.mockResolvedValue({ ...current, version: 4 })
    await templates.restore(current)
    expect(templates.active.value).toHaveLength(1)
  })

  it('a conflict reads the list again and says so without overwriting', async () => {
    mocks.listItemTemplates.mockResolvedValue([template('Visite')])
    const templates = useItemTemplates()
    await templates.load()
    mocks.saveItemTemplate.mockRejectedValue(new ApiError('conflit', 409))
    mocks.listItemTemplates.mockResolvedValue([template('Visite', { version: 5 })])
    const saved = await templates.save(templates.active.value[0]!, { name: 'Other' })
    expect(saved).toBeUndefined()
    expect(templates.notice.value).toContain('changed elsewhere')
    expect(templates.all.value[0]!.version).toBe(5)
  })
})
