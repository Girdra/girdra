import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope, nextTick, ref, type EffectScope } from 'vue'
import type { SavedView } from '@/lib/api'
import {
  builtinViewId,
  configurationFromState,
  defaultViewState,
  standardViewId,
} from '@/lib/listViews'
import { useListViews } from './useListViews'

const {
  listSavedViews,
  ensureStandardViews,
  createSavedView,
  updateSavedView,
  archiveSavedView,
  listOrganizationFields,
} = vi.hoisted(() => ({
  listSavedViews: vi.fn(),
  ensureStandardViews: vi.fn(),
  createSavedView: vi.fn(),
  updateSavedView: vi.fn(),
  archiveSavedView: vi.fn(),
  listOrganizationFields: vi.fn(),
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
    listSavedViews,
    ensureStandardViews,
    createSavedView,
    updateSavedView,
    archiveSavedView,
    listOrganizationFields,
  },
}))
const { ApiError } = await import('@/lib/api')

const saved = (id: string, extra: Partial<SavedView> = {}): SavedView => ({
  id,
  ownerId: 'owner',
  name: id,
  domain: 'follow_up_list',
  filters: {},
  sort: '',
  groupBy: '',
  density: 'confortable',
  version: 1,
  location: { level: 'list', id: 'list-1' },
  configuration: configurationFromState('list-1', defaultViewState('table')),
  ...extra,
})

let scope: EffectScope
function setup(views: SavedView[] = [], requested = '') {
  let current = [...views]
  listSavedViews.mockImplementation(async () => current)
  ensureStandardViews.mockImplementation(async (listId: string) => {
    const definitions = [
      { kind: 'list' as const, name: 'List' },
      { kind: 'board' as const, name: 'Board' },
      { kind: 'table' as const, name: 'Table' },
    ]
    const hasDefault = current.some(
      (view) => view.default && view.location?.level === 'list' && view.location.id === listId,
    )
    for (const { kind, name } of definitions) {
      const id = standardViewId(kind, listId)
      if (current.some((view) => view.id === id)) continue
      current.push(
        saved(id, {
          name,
          pinned: true,
          default: kind === 'list' && !hasDefault,
          configuration: configurationFromState(listId, defaultViewState(kind)),
          location: { level: 'list', id: listId },
        }),
      )
    }
  })
  const listId = ref('list-1')
  const requestedViewId = ref(requested)
  const composable = scope.run(() => useListViews(listId, requestedViewId))!
  return { ...composable, listId, requestedViewId }
}

describe('useListViews', () => {
  beforeEach(() => {
    scope = effectScope()
    localStorage.clear()
    for (const mock of [
      listSavedViews,
      ensureStandardViews,
      createSavedView,
      updateSavedView,
      archiveSavedView,
    ])
      mock.mockReset()
  })
  afterEach(() => {
    scope.stop()
    vi.useRealTimers()
  })

  it('creates the persisted standard views and opens an editable List', async () => {
    const views = setup()
    await views.load()
    expect(views.activeId.value).toBe(standardViewId('list', 'list-1'))
    expect(views.state.value.kind).toBe('list')
    expect(views.dirty.value).toBe(false)
    expect(views.canSave.value).toBe(true)
    expect(views.tabs.value.filter((tab) => tab.builtin)).toHaveLength(0)
    expect(ensureStandardViews).toHaveBeenCalledTimes(1)
    expect(createSavedView).not.toHaveBeenCalled()
  })

  it('merges simultaneous loadings and ignores the outdated answer after a change of list', async () => {
    const views = setup()
    let releaseFirst!: () => void
    const firstWait = new Promise<void>((resolve) => {
      releaseFirst = resolve
    })
    ensureStandardViews.mockImplementation(async (id: string) => {
      if (id === 'list-1') await firstWait
    })
    const list2View = saved('list-2-custom', {
      name: 'List 2',
      default: true,
      location: { level: 'list', id: 'list-2' },
      configuration: configurationFromState('list-2', defaultViewState('list')),
    })
    const list1View = saved('list-1-stale')
    listSavedViews.mockReset()
    listSavedViews.mockResolvedValueOnce([list2View]).mockResolvedValueOnce([list1View])

    const staleLoad = views.load()
    views.listId.value = 'list-2'
    await nextTick()
    await flushPromises()
    expect(views.savedViews.value).toEqual([list2View])
    releaseFirst()
    await staleLoad
    await flushPromises()
    expect(views.savedViews.value).toEqual([list2View])
    expect(ensureStandardViews).toHaveBeenCalledTimes(2)
  })

  it('resolves the old builtin URLs when going back and forward', async () => {
    const views = setup([], builtinViewId('board', 'list-1'))
    await views.load()
    expect(views.activeId.value).toBe(standardViewId('board', 'list-1'))

    views.requestedViewId.value = builtinViewId('table', 'list-1')
    await nextTick()
    expect(views.activeId.value).toBe(standardViewId('table', 'list-1'))

    views.requestedViewId.value = builtinViewId('board', 'list-1')
    await nextTick()
    expect(views.activeId.value).toBe(standardViewId('board', 'list-1'))
  })

  it('opens the view asked in the URL, or the default view', async () => {
    const list = [saved('a'), saved('b', { default: true })]
    const requested = setup(list, 'a')
    await requested.load()
    expect(requested.activeId.value).toBe('a')

    const fallback = setup(list, 'inconnue')
    await fallback.load()
    expect(fallback.activeId.value).toBe('b')
  })

  it('opens an initial view with business columns, filters and grouping unchanged', async () => {
    const initial = saved('system:view:entretien:echeances', {
      name: 'Due dates',
      default: true,
      pinned: true,
      protected: true,
      configuration: {
        ...configurationFromState('list-1', defaultViewState('list')),
        columns: [
          { field: 'title' },
          { field: 'status' },
          { field: 'dueAt' },
          { field: 'type' },
          { field: 'field:list-1:amountCents' },
        ],
        filters: [{ field: 'status', operator: 'in', values: ['To do', 'In progress'] }],
        sorts: [{ field: 'dueAt', direction: 'asc' }],
        groupBy: 'status',
      },
    })
    const views = setup([initial])
    await views.load()

    expect(views.activeId.value).toBe(initial.id)
    expect(views.state.value).toMatchObject({
      kind: 'list',
      columns: ['title', 'status', 'dueAt', 'type', 'field:list-1:amountCents'],
      filters: [{ field: 'status', operator: 'in', values: ['To do', 'In progress'] }],
      sorts: [{ field: 'dueAt', direction: 'asc' }],
      groupBy: 'status',
    })
    expect(views.dirty.value).toBe(false)
  })

  it('follows a view change asked in the URL', async () => {
    const views = setup([saved('a'), saved('b')])
    await views.load()
    views.requestedViewId.value = 'b'
    await nextTick()
    expect(views.activeId.value).toBe('b')
  })

  it('reports the unsaved changes and undoes them', async () => {
    const views = setup([saved('a')], 'a')
    await views.load()
    views.state.value.groupBy = 'type'
    views.search.value = 'transitoire'
    expect(views.dirty.value).toBe(true)
    views.revert()
    expect(views.state.value.groupBy).toBe('')
    expect(views.dirty.value).toBe(false)
  })

  it('does not save the search, which stays temporary', async () => {
    const views = setup([saved('a')], 'a')
    await views.load()
    views.search.value = 'sofa'
    expect(views.dirty.value).toBe(false)
    views.open(builtinViewId('table', 'list-1'))
    expect(views.search.value).toBe('')
  })

  it('saves the current configuration with the version of the view', async () => {
    const views = setup([saved('a', { version: 4 })], 'a')
    await views.load()
    updateSavedView.mockResolvedValue(saved('a', { version: 5 }))
    views.state.value.density = 'compact'
    views.state.value.groupBy = 'status'
    await views.save()
    expect(updateSavedView).toHaveBeenCalledWith(
      'a',
      expect.objectContaining({
        version: 4,
        density: 'compact',
        groupBy: 'status',
        location: { level: 'list', id: 'list-1' },
        configuration: expect.objectContaining({ density: 'compact', groupBy: 'status' }),
      }),
    )
    expect(views.dirty.value).toBe(false)
    expect(views.notice.value).toBe('View saved.')
  })

  it('saves the display of the empty columns of the Board with the view', async () => {
    const views = setup([saved('a', { version: 2 })], 'a')
    await views.load()
    updateSavedView.mockResolvedValue(saved('a', { version: 3 }))
    views.state.value.showEmptyColumns = true
    expect(views.dirty.value).toBe(true)
    await views.save()
    expect(updateSavedView).toHaveBeenCalledWith(
      'a',
      expect.objectContaining({
        version: 2,
        configuration: expect.objectContaining({ showEmptyColumns: true }),
      }),
    )
  })

  it('refuses to save a protected or built-in view', async () => {
    const views = setup([saved('p', { protected: true })], 'p')
    await views.load()
    views.state.value.groupBy = 'type'
    expect(views.canSave.value).toBe(false)
    await views.save()
    expect(updateSavedView).not.toHaveBeenCalled()
  })

  it('saves as a new view attached to the list and selects it', async () => {
    const views = setup()
    await views.load()
    views.state.value.filters = [{ field: 'title', operator: 'contains', values: ['x'] }]
    createSavedView.mockResolvedValue(saved('new', { name: 'Filtered' }))
    await views.saveAsNew('  Filtered ')
    expect(createSavedView).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'Filtered',
        domain: 'follow_up_list',
        location: { level: 'list', id: 'list-1' },
      }),
    )
    expect(views.activeId.value).toBe('new')
    expect(views.dirty.value).toBe(false)
  })

  it('saves the displayed view as a template, stored outside the list', async () => {
    const views = setup([saved('a', { name: 'Board' })], 'a')
    await views.load()
    views.state.value.groupBy = 'type'
    const template = saved('tpl', {
      name: 'Board Girdra',
      location: { level: 'template' },
      configuration: configurationFromState('list-1', { ...views.state.value }),
    })
    createSavedView.mockResolvedValue(template)
    expect(await views.saveAsTemplate('a', 'Board Girdra')).toBe(true)
    const body = createSavedView.mock.calls.at(-1)![0]
    expect(body).toMatchObject({
      name: 'Board Girdra',
      location: { level: 'template' },
      pinned: false,
    })
    expect(body.configuration.groupBy).toBe('type')
    expect(views.templates.value.map((view) => view.id)).toEqual(['tpl'])
    expect(views.tabs.value.some((tab) => tab.id === 'tpl')).toBe(false)
  })

  it('gives the reason of the server when the template cannot be saved', async () => {
    const views = setup([saved('a', { name: 'Board' })], 'a')
    await views.load()
    createSavedView.mockRejectedValue(new ApiError('Invalid view location.', 422))
    expect(await views.saveAsTemplate('a', 'Board Girdra')).toBe(false)
    expect(views.notice.value).toBe('Could not save this view template. Invalid view location.')
  })

  it('creates a view from a template by finding the fields by name', async () => {
    const source = {
      ...defaultViewState('board'),
      columns: ['title', 'field:src-prio', 'field:src-gone'],
      visibleStatuses: ['To do', 'Blocked'],
    }
    const template = saved('tpl', {
      name: 'Board Girdra',
      location: { level: 'template' },
      configuration: configurationFromState('list-src', source),
    })
    const views = setup([template])
    await views.load()
    const field = (id: string, listId: string, name: string) => ({
      id,
      listId,
      name,
      type: 'select',
      version: 1,
    })
    listOrganizationFields.mockImplementation(async (listId: string) =>
      listId === 'list-src'
        ? [field('src-prio', 'list-src', 'Priority'), field('src-gone', 'list-src', 'Lot')]
        : [field('dst-prio', 'list-1', 'priority')],
    )
    createSavedView.mockResolvedValue(saved('copy', { name: 'Board' }))
    expect(await views.createFromTemplate('tpl', 'Board', true, ['To do'])).toBe(true)
    const body = createSavedView.mock.calls.at(-1)![0]
    expect(body.location).toEqual({ level: 'list', id: 'list-1' })
    expect(body.configuration.listIds).toEqual(['list-1'])
    expect(body.configuration.kind).toBe('board')
    expect(body.configuration.columns.map((column: { field: string }) => column.field)).toEqual([
      'title',
      'field:dst-prio',
    ])
    expect(body.configuration.visibleStatuses).toEqual(['To do'])
    expect(views.notice.value).toContain('field “Lot”')
    expect(views.notice.value).toContain('status “Blocked”')
    expect(views.activeId.value).toBe('copy')
  })

  it('creates a pinned view of the chosen type', async () => {
    const views = setup()
    await views.load()
    createSavedView.mockResolvedValue(saved('cal', { name: 'Due dates', pinned: true }))
    await views.createView('Due dates', 'calendar', true)
    const body = createSavedView.mock.calls.find(([body]) => body.name === 'Due dates')![0]
    expect(body.pinned).toBe(true)
    expect(body.configuration.kind).toBe('calendar')
    expect(views.activeId.value).toBe('cal')
  })

  it('saves automatically after a delay when the option is on', async () => {
    const views = setup([saved('a')], 'a')
    await views.load()
    vi.useFakeTimers()
    updateSavedView.mockResolvedValue(saved('a', { version: 2 }))
    views.setAutosave(true)
    views.state.value.groupBy = 'type'
    await nextTick()
    expect(updateSavedView).not.toHaveBeenCalled()
    await vi.advanceTimersByTimeAsync(800)
    expect(updateSavedView).toHaveBeenCalledTimes(1)
    expect(JSON.parse(localStorage.getItem('girdra-list-view-autosave')!)).toEqual({ a: true })
  })

  it('saves a standard view automatically', async () => {
    const views = setup()
    await views.load()
    vi.useFakeTimers()
    const standardId = standardViewId('list', 'list-1')
    views.open(standardId)
    updateSavedView.mockResolvedValue(saved(standardId, { version: 2 }))
    views.setAutosave(true)
    views.state.value.groupBy = 'type'
    await nextTick()
    await vi.advanceTimersByTimeAsync(2000)
    expect(updateSavedView).toHaveBeenCalledWith(
      standardId,
      expect.objectContaining({ configuration: expect.objectContaining({ groupBy: 'type' }) }),
    )
  })

  it('reloads the views on a version conflict instead of overwriting', async () => {
    const views = setup([saved('a')], 'a')
    await views.load()
    updateSavedView.mockRejectedValue(new ApiError('conflit', 409))
    listSavedViews.mockResolvedValue([saved('a', { version: 9, name: 'Changed elsewhere' })])
    views.state.value.groupBy = 'type'
    await views.save()
    expect(views.notice.value).toContain('changed elsewhere')
    expect(views.tabs.value.find((tab) => tab.id === 'a')?.name).toBe('Changed elsewhere')
  })

  it('pins, protects and renames with the current version', async () => {
    const views = setup([saved('a', { version: 2 })], 'a')
    await views.load()
    updateSavedView.mockImplementation((_id, body) =>
      Promise.resolve(saved('a', { ...body, version: body.version + 1 })),
    )
    await views.togglePinned('a')
    expect(updateSavedView).toHaveBeenLastCalledWith(
      'a',
      expect.objectContaining({ pinned: true, version: 2 }),
    )
    await views.toggleProtected('a')
    expect(updateSavedView).toHaveBeenLastCalledWith(
      'a',
      expect.objectContaining({ protected: true, version: 3 }),
    )
    expect(views.isProtected.value).toBe(true)
    await views.rename('a', '  New name ')
    expect(updateSavedView).toHaveBeenLastCalledWith(
      'a',
      expect.objectContaining({ name: 'New name' }),
    )
    await views.rename('a', '   ')
    expect(updateSavedView).toHaveBeenCalledTimes(3)
  })

  it('setting a default view reloads the ones that the server released', async () => {
    const views = setup([saved('a', { default: true }), saved('b')], 'b')
    await views.load()
    updateSavedView.mockResolvedValue(saved('b', { default: true, version: 2 }))
    listSavedViews.mockResolvedValue([
      saved('a', { default: false, version: 2 }),
      saved('b', { default: true, version: 2 }),
    ])
    await views.toggleDefault('b')
    expect(views.tabs.value.filter((tab) => tab.isDefault).map((tab) => tab.id)).toEqual(['b'])
  })

  it('duplicates a built-in view with its state and a copy name', async () => {
    const views = setup()
    await views.load()
    createSavedView.mockResolvedValue(saved('copy'))
    await views.duplicate(standardViewId('table', 'list-1'))
    expect(createSavedView).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'Table (copy)',
        pinned: true,
        configuration: expect.objectContaining({ kind: 'table' }),
      }),
    )
  })

  it('moves a view by renumbering the order of the views of the same group', async () => {
    const views = setup([
      saved('a', { order: 1 }),
      saved('b', { order: 2 }),
      saved('c', { order: 3 }),
    ])
    await views.load()
    updateSavedView.mockImplementation((id, body) =>
      Promise.resolve(saved(id, { ...body, version: body.version + 1 })),
    )
    await views.move('c', -1)
    expect(updateSavedView.mock.calls.map(([id, body]) => [id, body.order])).toEqual([
      ['c', 2],
      ['b', 3],
    ])
    expect(
      views.tabs.value.filter((tab) => ['a', 'b', 'c'].includes(tab.id)).map((tab) => tab.id),
    ).toEqual(['a', 'c', 'b'])
  })

  it('moves a view to the first position of its group', async () => {
    const views = setup([
      saved('a', { order: 1 }),
      saved('b', { order: 2 }),
      saved('c', { order: 3 }),
    ])
    await views.load()
    updateSavedView.mockImplementation((id, body) =>
      Promise.resolve(saved(id, { ...body, version: body.version + 1 })),
    )
    await views.moveToStart('c')
    expect(updateSavedView.mock.calls.map(([id, body]) => [id, body.order])).toEqual([
      ['c', 1],
      ['a', 2],
      ['b', 3],
    ])
    expect(
      views.tabs.value.filter((tab) => ['a', 'b', 'c'].includes(tab.id)).map((tab) => tab.id),
    ).toEqual(['c', 'a', 'b'])
  })

  it('does not move a view beyond its pinned group', async () => {
    const views = setup([saved('a', { pinned: true, order: 1 }), saved('b', { order: 2 })])
    await views.load()
    await views.move('b', -1)
    expect(updateSavedView).not.toHaveBeenCalled()
  })

  it('deletes the active view and goes back to the default one', async () => {
    const views = setup([saved('a'), saved('b', { default: true })], 'a')
    await views.load()
    archiveSavedView.mockResolvedValue({})
    await views.remove('a')
    expect(archiveSavedView).toHaveBeenCalledWith('a', 1)
    expect(views.activeId.value).toBe('b')
    expect(views.tabs.value.some((tab) => tab.id === 'a')).toBe(false)
  })

  it('changes the view when the list changes', async () => {
    const views = setup([saved('a', { default: true })])
    await views.load()
    expect(views.activeId.value).toBe('a')
    views.listId.value = 'list-2'
    await flushPromises()
    expect(views.activeId.value).toBe(standardViewId('list', 'list-2'))
  })

  it('keeps the changes of a view when the tab changes, and marks its tab', async () => {
    const views = setup([saved('a'), saved('b')], 'a')
    await views.load()
    views.state.value.groupBy = 'type'
    await nextTick()
    views.open('b')
    expect(views.state.value.groupBy).toBe('')
    expect(views.modifiedIds.value).toEqual(['a'])
    views.open('a')
    expect(views.state.value.groupBy).toBe('type')
    expect(views.dirty.value).toBe(true)
    // Selecting the open tab again does not reset the view.
    views.open('a')
    expect(views.state.value.groupBy).toBe('type')
    views.revert()
    views.open('b')
    expect(views.modifiedIds.value).toEqual([])
  })

  it('a filter still empty does not edit the view and is not saved', async () => {
    const views = setup([saved('a')], 'a')
    await views.load()
    vi.useFakeTimers()
    views.setAutosave(true)
    views.state.value.filters = [{ field: 'title', operator: 'contains', values: [''] }]
    await nextTick()
    expect(views.dirty.value).toBe(false)
    await vi.advanceTimersByTimeAsync(2000)
    expect(updateSavedView).not.toHaveBeenCalled()
  })

  it('sends a change waiting for the automatic saving before changing the view', async () => {
    const views = setup([saved('a'), saved('b')], 'a')
    await views.load()
    vi.useFakeTimers()
    updateSavedView.mockResolvedValue(saved('a', { version: 2 }))
    views.setAutosave(true)
    views.state.value.groupBy = 'type'
    await nextTick()
    views.open('b')
    await vi.advanceTimersByTimeAsync(0)
    expect(updateSavedView).toHaveBeenCalledWith(
      'a',
      expect.objectContaining({ configuration: expect.objectContaining({ groupBy: 'type' }) }),
    )
    expect(views.modifiedIds.value).toEqual([])
  })

  it('sends a pending change when the list closes', async () => {
    const views = setup([saved('a')], 'a')
    await views.load()
    vi.useFakeTimers()
    updateSavedView.mockResolvedValue(saved('a', { version: 2 }))
    views.setAutosave(true)
    views.state.value.groupBy = 'type'
    await nextTick()
    views.listId.value = 'list-2'
    await nextTick()
    await vi.advanceTimersByTimeAsync(0)
    expect(updateSavedView).toHaveBeenCalledTimes(1)
  })

  it('does not send two saves at once and keeps the latest version', async () => {
    const views = setup([saved('a', { version: 1 })], 'a')
    await views.load()
    vi.useFakeTimers()
    let release!: () => void
    updateSavedView.mockImplementationOnce(
      (_id: string, body: SavedView) =>
        new Promise((resolve) => {
          release = () => resolve(saved('a', { ...body, version: 2 }))
        }),
    )
    updateSavedView.mockImplementation(async (_id: string, body: SavedView) =>
      saved('a', { ...body, version: body.version + 1 }),
    )
    views.setAutosave(true)
    views.state.value.groupBy = 'type'
    await nextTick()
    await vi.advanceTimersByTimeAsync(800)
    expect(views.autosaveStatus.value).toBe('saving')
    // Change while a save is running.
    views.state.value.groupBy = 'dueAt'
    await nextTick()
    await vi.advanceTimersByTimeAsync(800)
    expect(updateSavedView).toHaveBeenCalledTimes(1)
    release()
    await vi.advanceTimersByTimeAsync(800)
    expect(updateSavedView).toHaveBeenCalledTimes(2)
    expect(updateSavedView.mock.calls[1]![1]).toMatchObject({ version: 2, groupBy: 'dueAt' })
    expect(views.dirty.value).toBe(false)
    expect(views.autosaveStatus.value).toBe('saved')
  })

  it('does not enable the automatic saving of a protected view', async () => {
    localStorage.setItem('girdra-list-view-autosave', JSON.stringify({ p: true }))
    const views = setup([saved('p', { protected: true })], 'p')
    await views.load()
    expect(views.autosave.value).toBe(false)
  })

  it('saving as a new view moves the changes to it', async () => {
    const views = setup([saved('a')], 'a')
    await views.load()
    views.state.value.groupBy = 'type'
    createSavedView.mockImplementation(async (body: SavedView) => saved('new', body))
    await views.saveAsNew('By type')
    expect(views.activeId.value).toBe('new')
    expect(views.state.value.groupBy).toBe('type')
    expect(views.modifiedIds.value).toEqual([])
  })
})
