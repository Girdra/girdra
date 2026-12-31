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
  title: 'Relever',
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
  it('charge la règle de l’item et demande ses échéances au serveur', async () => {
    mocks.listRecurrenceRules.mockResolvedValue([rule()])
    mocks.previewRecurrence.mockResolvedValue(['2026-03-09T00:00:00Z', '2026-03-16T00:00:00Z'])
    const recurrence = useItemRecurrence(ref({ id: 'i1', listId: 'l1', title: 'Relever' }))
    await flushPromises()
    expect(mocks.listRecurrenceRules).toHaveBeenCalledWith('i1')
    expect(recurrence.rule.value?.id).toBe('r1')
    expect(recurrence.upcoming.value).toHaveLength(2)
    expect(mocks.previewRecurrence).toHaveBeenCalledWith(
      { id: 'i1', listId: 'l1', title: 'Relever' },
      expect.objectContaining({ frequency: 'weekly', weekdays: [1], strategy: 'reuse_task' }),
      expect.any(String),
      5,
    )
  })

  it('ignore une règle archivée et signale un chargement impossible', async () => {
    mocks.listRecurrenceRules.mockResolvedValue([rule({ archivedAt: 'x' })])
    const recurrence = useItemRecurrence(ref({ id: 'i1', listId: 'l1', title: 'Relever' }))
    await flushPromises()
    expect(recurrence.rule.value).toBeNull()
    mocks.listRecurrenceRules.mockRejectedValue(new Error('offline'))
    await recurrence.load()
    expect(recurrence.error.value).toBe('Impossible de charger la récurrence.')
  })

  it('relit la règle quand la date de l’item est replanifiée', async () => {
    mocks.listRecurrenceRules.mockResolvedValue([rule()])
    const target = ref({
      id: 'i1',
      listId: 'l1',
      title: 'Relever',
      dueAt: '2026-03-02T00:00:00Z',
    })
    useItemRecurrence(target)
    await flushPromises()
    mocks.listRecurrenceRules.mockClear()

    target.value = { ...target.value, dueAt: '2026-03-03T00:00:00Z' }
    await flushPromises()

    expect(mocks.listRecurrenceRules).toHaveBeenCalledWith('i1')
  })

  it('crée une règle, puis en enregistre une nouvelle version', async () => {
    const recurrence = useItemRecurrence(ref({ id: 'i1', listId: 'l1', title: 'Relever' }))
    await flushPromises()
    mocks.saveRecurrenceRule.mockResolvedValue(rule())
    await recurrence.save({ frequency: 'weekly', interval: 1, startAt: 'x' })
    expect(mocks.saveRecurrenceRule).toHaveBeenLastCalledWith(
      { id: 'i1', listId: 'l1', title: 'Relever' },
      expect.anything(),
      undefined,
    )
    mocks.saveRecurrenceRule.mockResolvedValue(rule({ version: 2, interval: 2 }))
    await recurrence.save({ frequency: 'weekly', interval: 2, startAt: 'x' })
    expect(mocks.saveRecurrenceRule).toHaveBeenLastCalledWith(
      { id: 'i1', listId: 'l1', title: 'Relever' },
      expect.anything(),
      expect.objectContaining({ id: 'r1', version: 1 }),
    )
    expect(recurrence.rule.value?.version).toBe(2)
  })

  it('met en pause, reprend et arrête (archive) la récurrence', async () => {
    mocks.listRecurrenceRules.mockResolvedValue([rule()])
    const recurrence = useItemRecurrence(ref({ id: 'i1', listId: 'l1', title: 'Relever' }))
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

  it('relit la règle sur un conflit au lieu d’écraser', async () => {
    mocks.listRecurrenceRules.mockResolvedValue([rule()])
    const recurrence = useItemRecurrence(ref({ id: 'i1', listId: 'l1', title: 'Relever' }))
    await flushPromises()
    mocks.saveRecurrenceRule.mockRejectedValue(new ApiError('conflit', 409))
    mocks.listRecurrenceRules.mockResolvedValue([rule({ version: 7 })])
    expect(await recurrence.save({ frequency: 'daily', interval: 1, startAt: 'x' })).toBeUndefined()
    expect(recurrence.notice.value).toContain('modifiée ailleurs')
    expect(recurrence.rule.value?.version).toBe(7)
  })

  it('affiche l’erreur de validation du serveur sans la réinterpréter', async () => {
    const recurrence = useItemRecurrence(ref({ id: 'i1', listId: 'l1', title: 'Relever' }))
    await flushPromises()
    mocks.saveRecurrenceRule.mockRejectedValue(new ApiError('Intervalle invalide', 422))
    await recurrence.save({ frequency: 'daily', interval: 1, startAt: 'x' })
    expect(recurrence.notice.value).toBe('Intervalle invalide')
  })
})
