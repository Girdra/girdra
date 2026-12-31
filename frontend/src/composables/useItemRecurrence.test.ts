import { flushPromises } from '@vue/test-utils'
import { ref } from 'vue'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { RecurrenceRule } from '@/lib/api'
import { useItemRecurrence } from './useItemRecurrence'

const mocks = vi.hoisted(() => ({
  listRecurrenceRules: vi.fn(),
  saveRecurrenceRule: vi.fn(),
  changeRecurrenceRule: vi.fn(),
  previewRecurrence: vi.fn(),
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

const rule = (extra: Partial<RecurrenceRule> = {}): RecurrenceRule => ({
  id: 'r1',
  target: 'task',
  targetId: 'i1',
  frequency: 'weekly',
  interval: 1,
  weekdays: [1],
  dayOfMonth: 0,
  position: null,
  month: 0,
  startAt: '2026-03-02T00:00:00Z',
  endAt: null,
  maxCount: 0,
  strategy: 'reuse_task',
  listId: 'l1',
  title: 'Read',
  paused: false,
  version: 1,
  archivedAt: null,
  ...extra,
})

beforeEach(() => {
  for (const mock of Object.values(mocks)) mock.mockReset()
  mocks.listRecurrenceRules.mockResolvedValue([])
  mocks.previewRecurrence.mockResolvedValue([])
})

describe('useItemRecurrence', () => {
  it('loads the rule of the item and asks the server for its due dates', async () => {
    mocks.listRecurrenceRules.mockResolvedValue([rule()])
    mocks.previewRecurrence.mockResolvedValue(['2026-03-09T00:00:00Z', '2026-03-16T00:00:00Z'])
    const recurrence = useItemRecurrence(ref({ id: 'i1', listId: 'l1', title: 'Read' }))
    await flushPromises()
    expect(mocks.listRecurrenceRules).toHaveBeenCalledWith('i1')
    expect(recurrence.rule.value?.id).toBe('r1')
    expect(recurrence.upcoming.value).toHaveLength(2)
    expect(mocks.previewRecurrence).toHaveBeenCalledWith(
      { id: 'i1', listId: 'l1', title: 'Read' },
      expect.objectContaining({ frequency: 'weekly', weekdays: [1], strategy: 'reuse_task' }),
      expect.any(String),
      5,
    )
  })

  it('ignores an archived rule and reports a failed loading', async () => {
    mocks.listRecurrenceRules.mockResolvedValue([rule({ archivedAt: 'x' })])
    const recurrence = useItemRecurrence(ref({ id: 'i1', listId: 'l1', title: 'Read' }))
    await flushPromises()
    expect(recurrence.rule.value).toBeNull()
    mocks.listRecurrenceRules.mockRejectedValue(new Error('offline'))
    await recurrence.load()
    expect(recurrence.error.value).toBe('Could not load the recurrence.')
  })

  it('reads the rule again when the date of the item is rescheduled', async () => {
    mocks.listRecurrenceRules.mockResolvedValue([rule()])
    const target = ref({
      id: 'i1',
      listId: 'l1',
      title: 'Read',
      dueAt: '2026-03-02T00:00:00Z',
    })
    useItemRecurrence(target)
    await flushPromises()
    mocks.listRecurrenceRules.mockClear()

    target.value = { ...target.value, dueAt: '2026-03-03T00:00:00Z' }
    await flushPromises()

    expect(mocks.listRecurrenceRules).toHaveBeenCalledWith('i1')
  })

  it('creates a rule, then saves a new version of it', async () => {
    const recurrence = useItemRecurrence(ref({ id: 'i1', listId: 'l1', title: 'Read' }))
    await flushPromises()
    mocks.saveRecurrenceRule.mockResolvedValue(rule())
    await recurrence.save({ frequency: 'weekly', interval: 1, startAt: 'x' })
    expect(mocks.saveRecurrenceRule).toHaveBeenLastCalledWith(
      { id: 'i1', listId: 'l1', title: 'Read' },
      expect.anything(),
      undefined,
    )
    mocks.saveRecurrenceRule.mockResolvedValue(rule({ version: 2, interval: 2 }))
    await recurrence.save({ frequency: 'weekly', interval: 2, startAt: 'x' })
    expect(mocks.saveRecurrenceRule).toHaveBeenLastCalledWith(
      { id: 'i1', listId: 'l1', title: 'Read' },
      expect.anything(),
      expect.objectContaining({ id: 'r1', version: 1 }),
    )
    expect(recurrence.rule.value?.version).toBe(2)
  })

  it('pauses, resumes and stops (archives) the recurrence', async () => {
    mocks.listRecurrenceRules.mockResolvedValue([rule()])
    const recurrence = useItemRecurrence(ref({ id: 'i1', listId: 'l1', title: 'Read' }))
    await flushPromises()
    mocks.changeRecurrenceRule.mockResolvedValue(rule({ paused: true, version: 2 }))
    await recurrence.pause()
    expect(recurrence.rule.value?.paused).toBe(true)
    mocks.changeRecurrenceRule.mockResolvedValue(rule({ version: 3 }))
    await recurrence.resume()
    expect(recurrence.rule.value?.paused).toBe(false)
    mocks.changeRecurrenceRule.mockResolvedValue(rule({ archivedAt: 'x', version: 4 }))
    await recurrence.remove()
    expect(recurrence.rule.value).toBeNull()
    expect(mocks.changeRecurrenceRule).toHaveBeenLastCalledWith(expect.anything(), 'archive')
  })

  it('reads the rule again on a conflict instead of overwriting', async () => {
    mocks.listRecurrenceRules.mockResolvedValue([rule()])
    const recurrence = useItemRecurrence(ref({ id: 'i1', listId: 'l1', title: 'Read' }))
    await flushPromises()
    mocks.saveRecurrenceRule.mockRejectedValue(new ApiError('conflit', 409))
    mocks.listRecurrenceRules.mockResolvedValue([rule({ version: 7 })])
    expect(await recurrence.save({ frequency: 'daily', interval: 1, startAt: 'x' })).toBeUndefined()
    expect(recurrence.notice.value).toContain('changed elsewhere')
    expect(recurrence.rule.value?.version).toBe(7)
  })

  it('shows the validation error of the server without changing it', async () => {
    const recurrence = useItemRecurrence(ref({ id: 'i1', listId: 'l1', title: 'Read' }))
    await flushPromises()
    mocks.saveRecurrenceRule.mockRejectedValue(new ApiError('Invalid interval', 422))
    await recurrence.save({ frequency: 'daily', interval: 1, startAt: 'x' })
    expect(recurrence.notice.value).toBe('Invalid interval')
  })
})
