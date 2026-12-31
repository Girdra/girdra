import { describe, expect, it } from 'vitest'
import type { OrganizationItem } from '@/lib/api'
import {
  activeFilterCount,
  applyViewState,
  defaultViewState,
  isClosedItem,
  nextSortField,
  removeFilterAt,
  savedStateKey,
  statusFilterChoices,
  toggleHeaderSort,
  toggleVisibleStatus,
  viewControls,
  withOperator,
} from './listViews'
import { viewMenu } from './viewMenu'

const item = (id: string, status: string, extra: Partial<OrganizationItem> = {}) =>
  ({
    id,
    listId: 'l',
    type: 'task',
    title: id,
    description: '',
    status,
    order: 0,
    ...extra,
  }) as OrganizationItem

describe('view controls', () => {
  it('hides the done or closed items according to the status groups', () => {
    const items = [item('a', 'To do'), item('b', 'Done'), item('c', 'Canceled'), item('d', '')]
    const state = { ...defaultViewState('list'), hideClosed: true }
    const closedStatuses = ['Done', 'Canceled']
    expect(applyViewState(items, state, '', { closedStatuses }).map(({ id }) => id)).toEqual([
      'a',
      'd',
    ])
    expect(isClosedItem(item('e', '', { completedAt: '2026-01-01' }), closedStatuses)).toBe(true)
    expect(applyViewState(items, defaultViewState('list'), '', { closedStatuses })).toHaveLength(4)
  })

  it('sorts on a header click without losing the multiple sort', () => {
    const sorts = [
      { field: 'status', direction: 'asc' as const },
      { field: 'title', direction: 'desc' as const },
    ]
    expect(toggleHeaderSort(sorts, 'dueAt')).toEqual([
      { field: 'dueAt', direction: 'asc' },
      ...sorts,
    ])
    expect(toggleHeaderSort(sorts, 'status')).toEqual([
      { field: 'status', direction: 'desc' },
      sorts[1],
    ])
    expect(toggleHeaderSort(sorts, 'title')).toEqual([sorts[0]])
    const full = [...sorts, { field: 'type', direction: 'asc' as const }]
    expect(toggleHeaderSort(full, 'dueAt')).toHaveLength(3)
  })

  it('never offers “Order” as a new sort criterion', () => {
    expect(nextSortField([], ['order', 'title', 'status'])).toBe('title')
    expect(
      nextSortField([{ field: 'title', direction: 'asc' }], ['order', 'title']),
    ).toBeUndefined()
  })

  it('keeps the value of a filter when the operator expects one of the same kind', () => {
    const filter = { field: 'dueAt', operator: 'before', values: ['2026-05-01'] }
    expect(withOperator(filter, 'after').values).toEqual(['2026-05-01'])
    expect(withOperator(filter, 'empty').values).toEqual([])
    expect(withOperator({ ...filter, operator: 'empty', values: [] }, 'on').values).toEqual([])
  })

  it('ignores the incomplete filters for “edited view” and the counter', () => {
    const base = defaultViewState('list')
    const editing = {
      ...base,
      filters: [{ field: 'title', operator: 'contains', values: [''] }],
    }
    expect(savedStateKey(editing)).toBe(savedStateKey(base))
    expect(activeFilterCount(editing)).toBe(0)
    const complete = { ...base, filters: [{ field: 'title', operator: 'contains', values: ['a'] }] }
    expect(savedStateKey(complete)).not.toBe(savedStateKey(base))
  })

  it('does not mark the OR mode as edited without at least two complete filters', () => {
    const base = defaultViewState('list')
    const oneCondition = {
      ...base,
      filters: [{ field: 'status', operator: 'in', values: ['In progress'] }],
    }
    const oneFilter = {
      ...oneCondition,
      filterLogic: 'or' as const,
    }
    expect(savedStateKey(oneFilter)).toBe(savedStateKey(oneCondition))

    const twoFilters = {
      ...oneFilter,
      filters: [
        ...oneFilter.filters,
        { field: 'completedAt', operator: 'older-than-days', values: ['3'] },
      ],
    }
    expect(savedStateKey(twoFilters)).not.toBe(savedStateKey({ ...twoFilters, filterLogic: 'and' }))
  })

  it('removes the right condition in the middle of a nested group', () => {
    const state = defaultViewState('list')
    state.filterExpression = {
      kind: 'group',
      logic: 'or',
      children: [
        { kind: 'filter', field: 'status', operator: 'in', values: ['In progress'] },
        {
          kind: 'group',
          logic: 'and',
          children: [
            { kind: 'filter', field: 'completedAt', operator: 'older-than-days', values: ['3'] },
            { kind: 'filter', field: 'dueAt', operator: 'empty', values: [] },
          ],
        },
      ],
    }
    state.filters = [
      { field: 'status', operator: 'in', values: ['In progress'] },
      { field: 'completedAt', operator: 'older-than-days', values: ['3'] },
      { field: 'dueAt', operator: 'empty', values: [] },
    ]
    state.filterLogic = 'or'

    const updated = removeFilterAt(state, 1)
    expect(updated.filters).toEqual([
      { field: 'status', operator: 'in', values: ['In progress'] },
      { field: 'dueAt', operator: 'empty', values: [] },
    ])
    expect(updated.filterExpression.children[1]).toMatchObject({
      kind: 'group',
      logic: 'and',
      children: [{ kind: 'filter', field: 'dueAt', operator: 'empty', values: [] }],
    })
  })

  it('offers the statuses of the list in the workflow order, then the others', () => {
    expect(statusFilterChoices(['To do', 'In progress', 'Done'], ['Old', 'Done'])).toEqual([
      'To do',
      'In progress',
      'Done',
      'Old',
    ])
  })

  it('keeps at least one status column visible on the Board', () => {
    const all = ['A', 'B', 'C']
    expect(toggleVisibleStatus(all, [], 'B', false)).toEqual(['A', 'C'])
    expect(toggleVisibleStatus(all, ['A', 'C'], 'B', true)).toEqual([])
    expect(toggleVisibleStatus(all, ['B'], 'B', false)).toEqual(['B'])
    expect(toggleVisibleStatus(all, ['C'], 'A', true)).toEqual(['A', 'C'])
  })

  it('only offers the settings that are useful to the type of view', () => {
    expect(viewControls('list')).toMatchObject({ group: true, density: true, children: true })
    expect(viewControls('board')).toMatchObject({
      group: false,
      density: false,
      boardColumns: true,
    })
    expect(viewControls('table').group).toBe(false)
  })

  it('the menu of a view turns the automatic saving on or off', () => {
    const tab = {
      id: 'v',
      name: 'View',
      kind: 'list' as const,
      icon: '',
      pinned: true,
      protected: false,
      isDefault: false,
      builtin: false,
    }
    const entry = (autosave: boolean, protectedView = false) =>
      viewMenu(
        { ...tab, protected: protectedView },
        { canLeft: true, canRight: true },
        autosave,
      ).find((candidate) => candidate.id === 'autosave')
    expect(entry(false)).toMatchObject({ label: 'Turn on autosave' })
    expect(entry(true)).toMatchObject({ label: 'Turn off autosave' })
    expect(entry(false, true)).toMatchObject({ disabled: true })
  })

  it('offers the CSV export in the menu of the standard and custom views', () => {
    const tab = {
      id: 'v',
      name: 'View',
      kind: 'list' as const,
      icon: '',
      pinned: false,
      protected: false,
      isDefault: false,
      builtin: false,
    }
    expect(viewMenu(tab, { canLeft: false, canRight: false })[0]).toMatchObject({
      id: 'export',
      label: 'Export the view as CSV',
    })
    expect(viewMenu({ ...tab, builtin: true }, { canLeft: false, canRight: false })).toEqual([
      expect.objectContaining({ id: 'export' }),
      expect.objectContaining({ id: 'save-template', label: 'Save as a template' }),
    ])
    expect(
      viewMenu(tab, { canLeft: false, canRight: false }).some(
        (entry) => entry.id === 'save-template',
      ),
    ).toBe(true)
  })

  it('shares a saved view, not a built-in one', () => {
    const tab = {
      id: 'v',
      name: 'View',
      kind: 'list' as const,
      icon: '',
      pinned: false,
      protected: true,
      isDefault: false,
      builtin: false,
    }
    const share = (builtin: boolean) =>
      viewMenu({ ...tab, builtin }, { canLeft: false, canRight: false }).find(
        (entry) => entry.id === 'share',
      )
    expect(share(false)).toMatchObject({ label: 'Share with a member…' })
    expect(share(false)).not.toHaveProperty('disabled')
    expect(share(true)).toBeUndefined()
  })
})
