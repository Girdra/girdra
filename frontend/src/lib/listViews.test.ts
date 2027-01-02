import { describe, expect, it } from 'vitest'
import type { OrganizationItem, SavedView, ViewConfiguration } from '@/lib/api'
import {
  isAssignedToMe,
  toggleAssignedToMe,
  applyViewState,
  builtinViewId,
  cloneState,
  configurationFromState,
  defaultTabId,
  defaultViewState,
  customValueTexts,
  distinctValues,
  filterLeaves,
  filterOperatorsFor,
  groupItems,
  isCompleteFilter,
  listViewTabs,
  matchesFilter,
  stateFromConfiguration,
  standardViewId,
  stateKey,
  withOperator,
  viewListId,
} from './listViews'

const item = (id: string, extra: Partial<OrganizationItem> = {}): OrganizationItem => ({
  id,
  listId: 'list-1',
  type: 'task',
  title: id,
  description: '',
  status: '',
  order: 0,
  version: 1,
  ...extra,
})

const items = [
  item('Sofa', { status: 'to buy', order: 3, dueAt: '2026-03-10T00:00:00Z' }),
  item('Lamp', { status: 'completed', order: 1, type: 'purchase', dueAt: '2026-01-05T23:30:00Z' }),
  item('Étagère', { status: 'to buy', order: 2 }),
  item('Rug', { order: 4, dueAt: '2026-02-01T08:00:00Z' }),
]

const view = (id: string, extra: Partial<SavedView> = {}): SavedView => ({
  id,
  ownerId: 'owner',
  name: id,
  domain: 'follow_up_list',
  filters: {},
  sort: '',
  groupBy: '',
  density: 'confortable',
  version: 1,
  configuration: { ...configurationFromState('list-1', defaultViewState('table')) },
  ...extra,
})

describe('applyViewState', () => {
  const titles = (state = defaultViewState('table'), search = '') =>
    applyViewState(items, state, search).map((entry) => entry.title)

  it('sorts by list order by default', () => {
    expect(titles()).toEqual(['Lamp', 'Étagère', 'Sofa', 'Rug'])
  })

  it('sorts and filters by the votes of the portal, which are only read', () => {
    const votes = { Sofa: 5, Rug: 2 }
    const sorted = applyViewState(
      items,
      { ...defaultViewState('table'), sorts: [{ field: 'portalVotes', direction: 'desc' }] },
      '',
      { votes },
    ).map((entry) => entry.title)
    expect(sorted).toEqual(['Sofa', 'Rug', 'Lamp', 'Étagère'])

    const filtered = applyViewState(
      items,
      {
        ...defaultViewState('table'),
        filters: [{ field: 'portalVotes', operator: 'at-least', values: ['2'] }],
      },
      '',
      { votes },
    ).map((entry) => entry.title)
    expect(filtered).toEqual(['Sofa', 'Rug'])
    expect(isCompleteFilter({ field: 'portalVotes', operator: 'at-least', values: ['x'] })).toBe(
      false,
    )
  })

  it('filters by status among several values and by search', () => {
    const state = defaultViewState('table')
    state.filters = [{ field: 'status', operator: 'in', values: ['to buy', 'completed'] }]
    expect(titles(state)).toEqual(['Lamp', 'Étagère', 'Sofa'])
    expect(titles(state, 'ÉTAG')).toEqual(['Étagère'])
  })

  it('searches an item by public id whatever the case and the hyphen', () => {
    const identified = item('target', { publicId: 'HS-394', title: 'Review the file' })
    const state = defaultViewState('table')
    expect(applyViewState([identified], state, 'hs-394').map(({ id }) => id)).toEqual(['target'])
    expect(applyViewState([identified], state, 'hs394').map(({ id }) => id)).toEqual(['target'])
    expect(applyViewState([identified], state, 'HS-394').map(({ id }) => id)).toEqual(['target'])
  })

  it('combines the filters with AND', () => {
    const state = defaultViewState('table')
    state.filters = [
      { field: 'status', operator: 'in', values: ['to buy'] },
      { field: 'title', operator: 'contains', values: ['sof'] },
    ]
    expect(titles(state)).toEqual(['Sofa'])
  })

  it('combines the filters with OR and ignores the incomplete ones', () => {
    const state = defaultViewState('table')
    state.filterLogic = 'or'
    state.filters = [
      { field: 'status', operator: 'in', values: ['completed'] },
      { field: 'title', operator: 'contains', values: ['sof'] },
    ]
    expect(titles(state)).toEqual(['Lamp', 'Sofa'])

    state.filters.push({ field: 'title', operator: 'contains', values: [''] })
    expect(titles(state)).toEqual(['Lamp', 'Sofa'])

    state.filters = [{ field: 'status', operator: 'in', values: [] }]
    expect(titles(state)).toEqual(['Lamp', 'Étagère', 'Sofa', 'Rug'])
  })

  it('respects the parentheses of the nested groups in a mixed expression', () => {
    const values = [
      item('old active', {
        status: 'In progress',
        completedAt: '2026-05-05T12:00:00Z',
        dueAt: '2026-05-11T00:00:00Z',
      }),
      item('to do without a due date', { status: 'To do' }),
      item('recent active without a due date', {
        status: 'In progress',
        completedAt: '2026-05-09T12:00:00Z',
      }),
      item('to do with a due date', { status: 'To do', dueAt: '2026-05-11T00:00:00Z' }),
    ]
    const statusActive = {
      kind: 'filter' as const,
      field: 'status',
      operator: 'in',
      values: ['In progress'],
    }
    const statusTodo = {
      kind: 'filter' as const,
      field: 'status',
      operator: 'in',
      values: ['To do'],
    }
    const state = defaultViewState('table')
    state.filterExpression = {
      kind: 'group',
      logic: 'or',
      children: [
        {
          kind: 'group',
          logic: 'and',
          children: [
            statusActive,
            { kind: 'filter', field: 'completedAt', operator: 'older-than-days', values: ['3'] },
          ],
        },
        {
          kind: 'group',
          logic: 'and',
          children: [statusTodo, { kind: 'filter', field: 'dueAt', operator: 'empty', values: [] }],
        },
      ],
    }
    state.filters = [
      statusActive,
      { field: 'completedAt', operator: 'older-than-days', values: ['3'] },
      statusTodo,
      { field: 'dueAt', operator: 'empty', values: [] },
    ]
    state.filterLogic = 'or'

    expect(
      applyViewState(values, state, '', {}, new Date('2026-05-10T12:00:00Z')).map(
        (entry) => entry.id,
      ),
    ).toEqual(['old active', 'to do without a due date'])
  })

  it('ignores the empty groups and the incomplete conditions of an expression', () => {
    const state = defaultViewState('table')
    state.filterExpression = {
      kind: 'group',
      logic: 'or',
      children: [
        { kind: 'group', logic: 'and', children: [] },
        { kind: 'filter', field: 'status', operator: 'in', values: [] },
      ],
    }
    state.filters = [{ field: 'status', operator: 'in', values: [] }]
    state.filterLogic = 'or'

    expect(titles(state)).toEqual(['Lamp', 'Étagère', 'Sofa', 'Rug'])
  })

  it('filters an old completion date AND an active status, then can switch to OR', () => {
    const values = [
      item('old active', { status: 'In progress', completedAt: '2026-05-05T12:00:00Z' }),
      item('recent active', { status: 'In progress', completedAt: '2026-05-09T12:00:00Z' }),
      item('old done', { status: 'Done', completedAt: '2026-05-01T12:00:00Z' }),
      item('recent done', { status: 'Done', completedAt: '2026-05-09T12:00:00Z' }),
    ]
    const state = defaultViewState('table')
    state.filters = [
      { field: 'completedAt', operator: 'older-than-days', values: ['3'] },
      { field: 'status', operator: 'in', values: ['In progress'] },
    ]
    const now = new Date('2026-05-10T12:00:00Z')

    expect(applyViewState(values, state, '', {}, now).map((entry) => entry.id)).toEqual([
      'old active',
    ])

    state.filterLogic = 'or'
    expect(applyViewState(values, state, '', {}, now).map((entry) => entry.id)).toEqual([
      'old active',
      'recent active',
      'old done',
    ])
  })

  it('sorts on several fields and puts the empty values last in both directions', () => {
    const state = defaultViewState('table')
    state.sorts = [{ field: 'dueAt', direction: 'asc' }]
    expect(titles(state)).toEqual(['Lamp', 'Rug', 'Sofa', 'Étagère'])
    state.sorts = [{ field: 'dueAt', direction: 'desc' }]
    expect(titles(state)).toEqual(['Sofa', 'Rug', 'Lamp', 'Étagère'])
    state.sorts = [
      { field: 'status', direction: 'asc' },
      { field: 'title', direction: 'desc' },
    ]
    expect(titles(state)).toEqual(['Lamp', 'Sofa', 'Étagère', 'Rug'])
  })

  it('sorts the Girdra id by number and keeps the missing or invalid ids at the end', () => {
    const itemsWithPublicIDs = [
      item('HS-10', { publicId: 'HS-10' }),
      item('HS-2', { publicId: 'HS-2' }),
      item('without an id'),
      item('HS-9', { publicId: 'HS-9' }),
      item('JWT-12', { publicId: 'JWT-12' }),
      item('JWT-2', { publicId: 'JWT-2' }),
      item('invalid id', { publicId: 'HS-invalid' }),
    ]
    const state = defaultViewState('table')
    state.sorts = [{ field: 'publicId', direction: 'asc' }]
    expect(applyViewState(itemsWithPublicIDs, state).map((entry) => entry.id)).toEqual([
      'HS-2',
      'HS-9',
      'HS-10',
      'JWT-2',
      'JWT-12',
      'without an id',
      'invalid id',
    ])

    state.sorts[0]!.direction = 'desc'
    expect(applyViewState(itemsWithPublicIDs, state).map((entry) => entry.id)).toEqual([
      'JWT-12',
      'JWT-2',
      'HS-10',
      'HS-9',
      'HS-2',
      'without an id',
      'invalid id',
    ])
  })

  it('uses the title and the status of the business source when they exist', () => {
    const linked = item('brut', { title: 'brut', status: 'brut' })
    linked.source = { available: true, title: 'Armchair', status: 'ordered' }
    const state = defaultViewState('table')
    state.filters = [{ field: 'status', operator: 'in', values: ['ordered'] }]
    expect(applyViewState([linked], state).map((entry) => entry.id)).toEqual(['brut'])
  })

  it('filters by hierarchy, including all the descendants', () => {
    const tree = [
      item('root', { isParent: true, depth: 0 }),
      item('child', { parentId: 'root', parentType: 'project', isParent: true, depth: 1 }),
      item('grandchild', { parentId: 'child', parentType: 'task', depth: 2 }),
      item('other'),
    ]
    const state = defaultViewState('table')
    state.filters = [{ field: 'descendants', operator: 'of', values: ['root'] }]
    expect(applyViewState(tree, state).map(({ id }) => id)).toEqual(['child', 'grandchild'])
    state.filters = [{ field: 'parentType', operator: 'eq', values: ['project'] }]
    expect(applyViewState(tree, state).map(({ id }) => id)).toEqual(['child'])
    state.filters = [{ field: 'hasParent', operator: 'eq', values: ['false'] }]
    expect(applyViewState(tree, state).map(({ id }) => id)).toEqual(['root', 'other'])
  })
})

describe('due date filters', () => {
  const lampe = items[1]!
  it('compares UTC days, without a time zone shift', () => {
    // 2026-01-05T23:30:00Z stays January 5 whatever the time zone of the browser.
    expect(matchesFilter(lampe, { field: 'dueAt', operator: 'on', values: ['2026-01-05'] })).toBe(
      true,
    )
    expect(
      matchesFilter(lampe, { field: 'dueAt', operator: 'before', values: ['2026-01-06'] }),
    ).toBe(true)
    expect(
      matchesFilter(lampe, { field: 'dueAt', operator: 'after', values: ['2026-01-05'] }),
    ).toBe(false)
  })

  it('tells an empty due date from a set one', () => {
    expect(matchesFilter(items[2]!, { field: 'dueAt', operator: 'empty', values: [] })).toBe(true)
    expect(matchesFilter(items[2]!, { field: 'dueAt', operator: 'not-empty', values: [] })).toBe(
      false,
    )
    expect(
      matchesFilter(items[2]!, { field: 'dueAt', operator: 'before', values: ['2030-01-01'] }),
    ).toBe(false)
  })
})

describe('completion date filters', () => {
  const now = new Date('2026-05-10T12:00:00Z')
  const completed = item('done', { completedAt: '2026-05-07T12:00:00Z' })
  const incomplete = item('open')

  it('compares the absolute days in UTC', () => {
    expect(
      matchesFilter(
        completed,
        { field: 'completedAt', operator: 'before', values: ['2026-05-08'] },
        [],
        now,
      ),
    ).toBe(true)
    expect(
      matchesFilter(
        completed,
        { field: 'completedAt', operator: 'after', values: ['2026-05-06'] },
        [],
        now,
      ),
    ).toBe(true)
  })

  it('compares the elapsed times strictly and leaves out the items that are not completed', () => {
    const older = { field: 'completedAt', operator: 'older-than-days', values: ['3'] }
    const newer = { field: 'completedAt', operator: 'newer-than-days', values: ['4'] }
    expect(matchesFilter(completed, older, [], now)).toBe(false)
    expect(matchesFilter(completed, newer, [], now)).toBe(true)
    expect(matchesFilter(incomplete, older, [], now)).toBe(false)
    expect(matchesFilter(incomplete, newer, [], now)).toBe(false)
  })

  it('detects the complete filters and does not reuse an absolute date as a number of days', () => {
    expect(
      isCompleteFilter({ field: 'completedAt', operator: 'older-than-days', values: ['3'] }),
    ).toBe(true)
    expect(
      isCompleteFilter({ field: 'completedAt', operator: 'older-than-days', values: ['3.5'] }),
    ).toBe(false)
    expect(
      withOperator(
        { field: 'completedAt', operator: 'before', values: ['2026-05-08'] },
        'older-than-days',
      ).values,
    ).toEqual([])
  })

  it('evaluates the relative filters again with the given time', () => {
    const state = defaultViewState('calendar')
    state.filters = [{ field: 'completedAt', operator: 'older-than-days', values: ['3'] }]
    expect(applyViewState([completed], state, '', {}, now)).toHaveLength(0)
    expect(
      applyViewState([completed], state, '', {}, new Date('2026-05-11T12:00:00Z')),
    ).toHaveLength(1)
  })
})

describe('incomplete filters', () => {
  it('filter nothing until a value is chosen', () => {
    const state = defaultViewState('table')
    state.filters = [
      { field: 'status', operator: 'in', values: [] },
      { field: 'title', operator: 'contains', values: ['  '] },
      { field: 'dueAt', operator: 'before', values: [''] },
    ]
    expect(applyViewState(items, state)).toHaveLength(items.length)
    expect(state.filters.map(isCompleteFilter)).toEqual([false, false, false])
  })

  it('are never saved in the configuration', () => {
    const state = defaultViewState('table')
    state.filters = [
      { field: 'status', operator: 'in', values: [] },
      { field: 'status', operator: 'in', values: ['completed'] },
      { field: 'dueAt', operator: 'empty', values: [] },
      { field: 'dueAt', operator: 'on', values: ['demain'] },
      { field: 'completedAt', operator: 'older-than-days', values: [''] },
    ]
    expect(configurationFromState('list-1', state).filters).toEqual([
      { field: 'status', operator: 'in', values: ['completed'] },
      { field: 'dueAt', operator: 'empty', values: [] },
    ])
  })
})

describe('groupItems', () => {
  it('does not group without a field', () => {
    expect(groupItems(items, '')).toEqual([{ key: '', label: '', items }])
  })

  it('groups by status with “No status” last', () => {
    const groups = groupItems(applyViewState(items, defaultViewState('table')), 'status')
    expect(groups.map((group) => [group.label, group.items.length])).toEqual([
      ['completed', 1],
      ['to buy', 2],
      ['No status', 1],
    ])
  })

  it('groups by type and by due date in chronological order', () => {
    expect(groupItems(items, 'type').map((group) => group.label)).toEqual(['purchase', 'task'])
    // the displayed name changes, not the stored value
    expect(
      groupItems(items, 'type', { typeLabel: (type) => type.toUpperCase() }).map((group) => [
        group.key,
        group.label,
      ]),
    ).toEqual([
      ['purchase', 'PURCHASE'],
      ['task', 'TASK'],
    ])
    expect(groupItems(items, 'dueAt').map((group) => group.key)).toEqual([
      '2026-01-05',
      '2026-02-01',
      '2026-03-10',
      '',
    ])
    expect(groupItems(items, 'dueAt').at(-1)?.label).toBe('No due date')
  })

  it('groups the tags by canonical set, whatever their order', () => {
    const field = {
      id: 'standard:tags:list-1',
      listId: 'list-1',
      name: 'Tags',
      type: 'tags',
      version: 1,
    }
    const tagged = [
      item('first', { fields: { [field.id]: { type: 'tags', options: ['Urgent', 'Home'] } } }),
      item('permuted', { fields: { [field.id]: { type: 'tags', options: ['Home', 'Urgent'] } } }),
      item('other', { fields: { [field.id]: { type: 'tags', options: ['Urgent'] } } }),
      item('empty', { fields: { [field.id]: { type: 'tags', options: [] } } }),
      item('unset'),
    ]

    const groups = groupItems(tagged, `field:${field.id}`, { fields: [field] })

    const groupsByLabel = new Map(groups.map((group) => [group.label, group]))
    expect(groupsByLabel.get('Home, Urgent')?.items.map(({ id }) => id)).toEqual([
      'first',
      'permuted',
    ])
    expect(groupsByLabel.get('Urgent')?.items.map(({ id }) => id)).toEqual(['other'])
    expect(groupsByLabel.get('No tags')?.items.map(({ id }) => id)).toEqual(['empty', 'unset'])
  })

  it('groups and sorts the priorities in their standard order', () => {
    const field = {
      id: 'standard:priority:list-1',
      listId: 'list-1',
      name: 'Priority',
      type: 'select',
      provenance: 'standard:priority',
      options: ['Urgent', 'High', 'Normal', 'Low'],
      version: 1,
    }
    const prioritized = [
      item('low', { fields: { [field.id]: { type: 'select', option: 'Low' } } }),
      item('normal', { fields: { [field.id]: { type: 'select', option: 'Normal' } } }),
      item('high', { fields: { [field.id]: { type: 'select', option: 'High' } } }),
      item('urgent', { fields: { [field.id]: { type: 'select', option: 'Urgent' } } }),
      item('none'),
    ]
    const groups = groupItems(prioritized, `field:${field.id}`, { fields: [field] })
    expect(groups.map((group) => group.label)).toEqual([
      'Urgent',
      'High',
      'Normal',
      'Low',
      'No priority',
    ])

    const state = defaultViewState('table')
    state.sorts = [{ field: `field:${field.id}`, direction: 'asc' }]
    expect(applyViewState(prioritized, state, '', { fields: [field] }).map(({ id }) => id)).toEqual(
      ['urgent', 'high', 'normal', 'low', 'none'],
    )

    state.sorts = [{ field: `field:${field.id}`, direction: 'desc' }]
    expect(applyViewState(prioritized, state, '', { fields: [field] }).map(({ id }) => id)).toEqual(
      ['low', 'normal', 'high', 'urgent', 'none'],
    )
  })
})

describe('configuration of a view', () => {
  it('round trip state ↔ configuration without loss', () => {
    const state = defaultViewState('table')
    state.filters = [
      { field: 'status', operator: 'in', values: ['completed'] },
      { field: 'completedAt', operator: 'older-than-days', values: ['3'] },
    ]
    state.filterLogic = 'or'
    state.filterExpression = {
      kind: 'group',
      logic: 'or',
      children: state.filters.map((filter) => ({ kind: 'filter', ...filter })),
    }
    state.sorts = [{ field: 'title', direction: 'desc' }]
    state.groupBy = 'type'
    state.density = 'compact'
    state.columns = ['title', 'type']
    state.showEmptyColumns = true
    const config = configurationFromState('list-1', state)
    expect(config.showEmptyColumns).toBe(true)
    expect(config.filterLogic).toBe('or')
    expect(config.listIds).toEqual(['list-1'])
    expect(stateFromConfiguration(config)).toEqual(state)
  })

  it('saves and restores the tree of groups without flattening it', () => {
    const state = defaultViewState('table')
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
    state.filters = filterLeaves(state.filterExpression)
    state.filterLogic = state.filterExpression.logic

    const config = configurationFromState('list-1', state)
    expect(config.filters).toEqual([])
    expect(config.filterExpression).toMatchObject({
      logic: 'or',
      groups: [{ id: 'group-1', logic: 'and', order: 1 }],
      filters: [
        { order: 0, field: 'status', operator: 'in', values: ['In progress'] },
        {
          parentId: 'group-1',
          order: 0,
          field: 'completedAt',
          operator: 'older-than-days',
          values: ['3'],
        },
        { parentId: 'group-1', order: 1, field: 'dueAt', operator: 'empty', values: [] },
      ],
    })
    expect(stateFromConfiguration(config)).toEqual(state)
  })

  it('leaves out an empty groupBy and stays valid for the API', () => {
    const config = configurationFromState('list-1', { ...defaultViewState('table'), groupBy: '' })
    expect('groupBy' in config).toBe(false)
  })

  it('hides the empty columns of the Board by default and only stores their display', () => {
    expect(defaultViewState('board').showEmptyColumns).toBe(false)
    expect('showEmptyColumns' in configurationFromState('list-1', defaultViewState('board'))).toBe(
      false,
    )
    const legacy = configurationFromState('list-1', defaultViewState('board'))
    expect(stateFromConfiguration(legacy)?.showEmptyColumns).toBe(false)
    expect(stateFromConfiguration({ ...legacy, showEmptyColumns: true })?.showEmptyColumns).toBe(
      true,
    )
  })

  it('recovers from an incomplete or unknown configuration', () => {
    const fallback = stateFromConfiguration({
      kind: 'inconnu',
      listIds: [],
      columns: [{ field: 'custom' }],
      filters: [],
      sorts: [{ field: 'title', direction: 'bizarre' }],
      density: 'x',
    } as unknown as ViewConfiguration)
    expect(fallback?.kind).toBe('list')
    expect(fallback?.columns).toEqual(['title', 'status', 'dueAt'])
    expect(fallback?.filterLogic).toBe('and')
    expect(fallback?.sorts).toEqual([{ field: 'title', direction: 'asc' }])
    expect(fallback?.density).toBe('comfortable')
    expect(stateFromConfiguration(undefined)).toBeUndefined()
  })

  it('detects a change with the state key, not with the identity', () => {
    const state = defaultViewState('list')
    const copy = cloneState(state)
    expect(stateKey(copy)).toBe(stateKey(state))
    copy.filters.push({ field: 'title', operator: 'contains', values: ['x'] })
    expect(stateKey(copy)).not.toBe(stateKey(state))
  })
})

describe('tabs of a list', () => {
  it('places the pinned views before the built-in ones, then the ordered views of the right list', () => {
    const tabs = listViewTabs('list-1', [
      view('c', { order: 1 }),
      view('b', { pinned: true, order: 5 }),
      view('a', { pinned: true, order: 2 }),
      view('autre', { location: { level: 'list', id: 'list-2' } }),
      view('archived', { archivedAt: '2026-01-01T00:00:00Z' }),
      view('without-configuration', { configuration: undefined as unknown as ViewConfiguration }),
    ])
    expect(tabs.map((tab) => tab.id)).toEqual([
      'a',
      'b',
      builtinViewId('list', 'list-1'),
      builtinViewId('board', 'list-1'),
      builtinViewId('table', 'list-1'),
      'c',
    ])
    expect(tabs.filter((tab) => tab.builtin)).toHaveLength(3)
  })

  it('finds the list of an old view without a location', () => {
    expect(viewListId(view('legacy'))).toBe('list-1')
    const multi = view('multi')
    multi.configuration = { ...multi.configuration!, listIds: ['a', 'b'] }
    expect(viewListId(multi)).toBe('')
    expect(listViewTabs('list-1', [view('legacy')]).map((tab) => tab.id)).toContain('legacy')
  })

  it('opens the default view, the oldest one when there are duplicates, or List', () => {
    const tabs = listViewTabs('list-1', [
      view('x', { default: true, order: 2 }),
      view('y', { default: true, order: 1 }),
    ])
    expect(defaultTabId(tabs)).toBe('y')
    expect(defaultTabId(listViewTabs('list-1', []))).toBe(builtinViewId('list', 'list-1'))
  })

  it('replaces the built-in tabs by their persisted standard views without duplicates', () => {
    const list = view(standardViewId('list', 'list-1'), {
      name: 'List',
      configuration: configurationFromState('list-1', defaultViewState('list')),
    })
    const board = view(standardViewId('board', 'list-1'), {
      name: 'Board',
      configuration: configurationFromState('list-1', defaultViewState('board')),
    })
    const tabs = listViewTabs('list-1', [list, board])
    expect(tabs.map((tab) => tab.id)).toContain(list.id)
    expect(tabs.map((tab) => tab.id)).toContain(board.id)
    expect(tabs.filter((tab) => tab.builtin).map((tab) => tab.kind)).toEqual(['table'])
  })

  it('does not take a custom view named like a standard one for that standard view', () => {
    const customList = view('custom-list-name', { name: 'List' })
    const tabs = listViewTabs('list-1', [customList])
    expect(tabs.find((tab) => tab.id === customList.id)?.standard).toBe(false)
    expect(tabs.find((tab) => tab.id === builtinViewId('list', 'list-1'))?.builtin).toBe(true)
  })

  it('only shows the shared views when only views are shared', () => {
    const shared = view('shared', { name: 'Quotes' })
    const tabs = listViewTabs('list-1', [shared], { builtin: false })
    expect(tabs.map((tab) => tab.id)).toEqual(['shared'])
    expect(defaultTabId(tabs)).toBe('shared')
  })
})

describe('valeurs distinctes', () => {
  it('lists the statuses and types in use, sorted, without an empty one', () => {
    expect(distinctValues(items, 'status')).toEqual(['completed', 'to buy'])
    expect(distinctValues(items, 'type')).toEqual(['purchase', 'task'])
  })
})

describe('groupItems follows the workflow', () => {
  const todo = item('t', { status: 'To do' })
  const doing = item('d', { status: 'In progress' })
  const done = item('f', { status: 'Done' })
  const legacy = item('l', { status: 'Other' })
  const none = item('n')

  it('follows the workflow order rather than the alphabet, with unknown statuses then “no status” at the end', () => {
    const groups = groupItems([done, none, legacy, doing, todo], 'status', {
      statusOrder: ['To do', 'In progress', 'Done'],
    })
    expect(groups.map((group) => group.label)).toEqual([
      'To do',
      'In progress',
      'Done',
      'Other',
      'No status',
    ])
  })

  it('shows the empty statuses that are asked for, so that an item can be dropped there', () => {
    const groups = groupItems([todo], 'status', {
      statusOrder: ['To do', 'In progress', 'Done'],
      includeStatuses: ['To do', 'In progress', 'Done'],
    })
    expect(groups.map((group) => [group.label, group.items.length])).toEqual([
      ['To do', 1],
      ['In progress', 0],
      ['Done', 0],
    ])
  })

  it('adds no empty status for another grouping', () => {
    expect(
      groupItems([todo], 'type', { includeStatuses: ['In progress'] }).map((group) => group.key),
    ).toEqual(['task'])
  })
})

describe('filters on the custom fields', () => {
  const withFields = [
    item('a', { fields: { prio: { type: 'select', option: 'High' } } }),
    item('b', {
      fields: {
        prio: { type: 'select', option: 'Low' },
        note: { type: 'text', text: 'Call the building manager' },
      },
    }),
    item('c', {
      fields: {
        tags: { type: 'multi-select', options: ['toit', 'urgent'] },
        done: { type: 'checkbox', checkbox: true },
      },
    }),
    item('d'),
  ]
  const ids = (filter: { field: string; operator: string; values: string[] }) => {
    const state = defaultViewState('list')
    state.filters = [filter]
    return applyViewState(withFields, state).map((entry) => entry.id)
  }

  it('filters a choice by values', () => {
    expect(ids({ field: 'field:prio', operator: 'in', values: ['High'] })).toEqual(['a'])
    expect(ids({ field: 'field:prio', operator: 'in', values: ['High', 'Low'] }).sort()).toEqual([
      'a',
      'b',
    ])
  })

  it('filters a text by fragment, whatever the case', () => {
    expect(ids({ field: 'field:note', operator: 'contains', values: ['MANAGER'] })).toEqual(['b'])
  })

  it('filters a multiple choice and a checkbox', () => {
    expect(ids({ field: 'field:tags', operator: 'in', values: ['urgent'] })).toEqual(['c'])
    expect(ids({ field: 'field:done', operator: 'eq', values: ['true'] })).toEqual(['c'])
    expect(ids({ field: 'field:done', operator: 'eq', values: ['false'] }).sort()).toEqual([
      'a',
      'b',
      'd',
    ])
  })

  it('filters the Tags field independently from the Multiple choice type', () => {
    const withTags = [
      item('tagged', {
        fields: { 'standard:tags': { type: 'tags', options: ['Urgent', 'Home'] } },
      }),
      item('multi', { fields: { choices: { type: 'multi-select', options: ['Urgent'] } } }),
      item('empty'),
    ]
    const state = defaultViewState('list')
    state.filters = [{ field: 'field:standard:tags', operator: 'in', values: ['Urgent'] }]
    expect(applyViewState(withTags, state).map((entry) => entry.id)).toEqual(['tagged'])
  })

  it('tells set from empty', () => {
    expect(ids({ field: 'field:prio', operator: 'empty', values: [] }).sort()).toEqual(['c', 'd'])
    expect(ids({ field: 'field:prio', operator: 'not-empty', values: [] }).sort()).toEqual([
      'a',
      'b',
    ])
  })

  it('compares the custom date fields by UTC day', () => {
    const values = [
      item('before', { fields: { date: { type: 'date', date: '2026-11-01T00:00:00Z' } } }),
      item('on', { fields: { date: { type: 'date', date: '2026-11-02T00:00:00Z' } } }),
      item('after', { fields: { date: { type: 'date', date: '2026-11-03T00:00:00Z' } } }),
      item('empty'),
    ]
    const state = defaultViewState('list')
    state.filters = [{ field: 'field:date', operator: 'on', values: ['2026-11-02'] }]
    expect(applyViewState(values, state).map((entry) => entry.id)).toEqual(['on'])
    state.filters = [{ field: 'field:date', operator: 'before', values: ['2026-11-02'] }]
    expect(applyViewState(values, state).map((entry) => entry.id)).toEqual(['before'])
    state.filters = [{ field: 'field:date', operator: 'after', values: ['2026-11-02'] }]
    expect(applyViewState(values, state).map((entry) => entry.id)).toEqual(['after'])
  })

  it('ignores a filter without a value: it is neither applied nor saved', () => {
    const incomplete = { field: 'field:prio', operator: 'in', values: [] }
    expect(isCompleteFilter(incomplete)).toBe(false)
    expect(ids(incomplete)).toHaveLength(4)
    expect(isCompleteFilter({ field: 'field:prio', operator: 'empty', values: [] })).toBe(true)
  })

  it('offers operators that suit the type of the field', () => {
    const operators = (type: string) =>
      filterOperatorsFor('field:x', { type }).map((entry) => entry.operator)
    expect(operators('select')).toEqual(['in', 'empty', 'not-empty'])
    expect(operators('text')).toEqual(['contains', 'empty', 'not-empty'])
    expect(operators('checkbox')).toEqual(['eq'])
    expect(operators('number')).toEqual(['eq', 'empty', 'not-empty'])
    expect(operators('date')).toEqual(['before', 'on', 'after', 'empty', 'not-empty'])
    expect(filterOperatorsFor('status').map((entry) => entry.operator)).toEqual(['in'])
  })

  it('reads the comparable texts of a value', () => {
    expect(customValueTexts({ type: 'amount', amount: 12500 })).toEqual(['125.00'])
    expect(customValueTexts({ type: 'checkbox', checkbox: false })).toEqual([])
    expect(customValueTexts(undefined)).toEqual([])
  })
})

describe('assignation', () => {
  const assigned: OrganizationItem[] = [
    {
      id: 'a',
      listId: 'l',
      type: 'task',
      title: 'A',
      description: '',
      status: '',
      order: 1,
      version: 1,
      assignees: ['camille'],
    },
    {
      id: 'b',
      listId: 'l',
      type: 'task',
      title: 'B',
      description: '',
      status: '',
      order: 2,
      version: 1,
      assignees: ['owner', 'lea'],
    },
    {
      id: 'c',
      listId: 'l',
      type: 'task',
      title: 'C',
      description: '',
      status: '',
      order: 3,
      version: 1,
    },
  ]

  it('“Assigned to me” keeps the items of the signed-in person and can be removed', () => {
    const state = toggleAssignedToMe(defaultViewState('list'))
    expect(isAssignedToMe(state)).toBe(true)
    expect(applyViewState(assigned, state, '', { me: 'camille' }).map((item) => item.id)).toEqual([
      'a',
    ])
    expect(applyViewState(assigned, state, '', { me: 'owner' }).map((item) => item.id)).toEqual([
      'b',
    ])
    const cleared = toggleAssignedToMe(state)
    expect(isAssignedToMe(cleared)).toBe(false)
    expect(applyViewState(assigned, cleared, '', { me: 'camille' })).toHaveLength(3)
  })

  it('adds the shortcut to OR conditions without replacing them', () => {
    const base = {
      ...defaultViewState('list'),
      filterLogic: 'or' as const,
      filters: [
        { field: 'title', operator: 'contains', values: ['A'] },
        { field: 'title', operator: 'contains', values: ['B'] },
      ],
    }
    const state = toggleAssignedToMe(base)
    expect(applyViewState(assigned, state, '', { me: 'lea' }).map((item) => item.id)).toEqual(['b'])
    expect(isAssignedToMe(state)).toBe(true)
  })

  it('filters the items without an assigned person', () => {
    const state = {
      ...defaultViewState('list'),
      filters: [{ field: 'assignees', operator: 'empty', values: [] }],
    }
    expect(applyViewState(assigned, state).map((item) => item.id)).toEqual(['c'])
  })
})
