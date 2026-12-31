import { describe, expect, it } from 'vitest'
import type { OrganizationField, SavedView } from '@/lib/api'
import { defaultViewState, withFilterExpression, type ViewState } from '@/lib/listViews'
import {
  activeViewTemplates,
  adaptTemplateState,
  isViewTemplate,
  templateSummary,
} from './viewTemplates'

const field = (id: string, name: string, type = 'text', extra = {}): OrganizationField => ({
  id,
  listId: 'l',
  name,
  type,
  version: 1,
  ...extra,
})

const board = (extra: Partial<ViewState> = {}): ViewState => ({
  ...defaultViewState('board'),
  ...extra,
})

describe('view templates', () => {
  it('recognizes the templates and ignores the archived ones', () => {
    const view = (id: string, extra: Partial<SavedView> = {}): SavedView => ({
      id,
      ownerId: 'o',
      name: id,
      domain: 'follow_up_list',
      filters: {},
      sort: '',
      groupBy: '',
      density: 'confortable',
      version: 1,
      configuration: {
        kind: 'board',
        listIds: ['l'],
        columns: [],
        filters: [],
        sorts: [],
        density: 'comfortable',
      },
      ...extra,
    })
    const views = [
      view('b', { location: { level: 'template' } }),
      view('a', { location: { level: 'template' } }),
      view('old', { location: { level: 'template' }, archivedAt: 'x' }),
      view('list', { location: { level: 'list', id: 'l' } }),
    ]
    expect(isViewTemplate(views[0]!)).toBe(true)
    expect(isViewTemplate(views[3]!)).toBe(false)
    expect(activeViewTemplates(views).map((entry) => entry.id)).toEqual(['a', 'b'])
  })

  it('keeps what does not depend on the list as it is', () => {
    const state = board({ columns: ['title', 'type'], groupBy: 'status', showEmptyColumns: true })
    const { state: adapted, dropped } = adaptTemplateState(state, {
      sourceFields: [],
      targetFields: [],
      targetStatuses: [],
    })
    expect(adapted.columns).toEqual(['title', 'type'])
    expect(adapted.groupBy).toBe('status')
    expect(adapted.showEmptyColumns).toBe(true)
    expect(dropped).toEqual([])
  })

  it('finds the fields by name and type, removes the others and reports them', () => {
    const state = withFilterExpression(
      board({
        columns: ['title', 'field:tags-src', 'field:lot'],
        sorts: [{ field: 'field:lot', direction: 'asc' }],
        groupBy: 'field:lot',
      }),
      {
        kind: 'group',
        logic: 'or',
        children: [
          { kind: 'filter', field: 'field:tags-src', operator: 'contains', values: ['ui'] },
          { kind: 'filter', field: 'completedAt', operator: 'newer-than-days', values: ['1'] },
        ],
      },
    )
    const { state: adapted, dropped } = adaptTemplateState(state, {
      sourceFields: [field('tags-src', 'Tags', 'tags'), field('lot', 'Lot', 'number')],
      targetFields: [field('tags-dst', 'tags', 'tags'), field('lot-text', 'Lot', 'text')],
      targetStatuses: [],
    })
    expect(adapted.columns).toEqual(['title', 'field:tags-dst'])
    expect(adapted.sorts).toEqual([])
    expect(adapted.groupBy).toBe('')
    expect(adapted.filters.map((filter) => filter.field)).toEqual(['field:tags-dst', 'completedAt'])
    expect(adapted.filterLogic).toBe('or')
    expect(dropped).toEqual(['field “Lot”'])
  })

  it('only keeps the statuses that exist in the target list', () => {
    const state = withFilterExpression(board({ visibleStatuses: ['Not started', 'To deploy'] }), {
      kind: 'group',
      logic: 'and',
      children: [
        { kind: 'filter', field: 'status', operator: 'in', values: ['To deploy'] },
        { kind: 'filter', field: 'type', operator: 'in', values: ['Bug'] },
      ],
    })
    const { state: adapted, dropped } = adaptTemplateState(state, {
      sourceFields: [],
      targetFields: [],
      targetStatuses: ['Not started', 'In progress'],
    })
    expect(adapted.visibleStatuses).toEqual(['Not started'])
    expect(adapted.filters).toEqual([{ field: 'type', operator: 'in', values: ['Bug'] }])
    expect(dropped).toEqual(['status “To deploy”'])
  })

  it('sums up in words what the template will keep', () => {
    const labels: Record<string, string> = {
      title: 'Title',
      type: 'Type',
      status: 'Status',
      publicId: 'Id',
      completedAt: 'Completion date',
    }
    const state = withFilterExpression(
      board({
        columns: ['title', 'type'],
        sorts: [{ field: 'publicId', direction: 'desc' }],
        groupBy: 'status',
        visibleStatuses: ['In progress', 'Closed'],
      }),
      {
        kind: 'group',
        logic: 'or',
        children: [
          { kind: 'filter', field: 'completedAt', operator: 'newer-than-days', values: ['1'] },
          { kind: 'filter', field: 'status', operator: 'in', values: ['In progress'] },
        ],
      },
    )
    expect(templateSummary(state, (field) => labels[field] ?? field)).toEqual([
      'Type of view: Board',
      'Filters (2): Completion date, Status',
      'Sorted by: Id (descending)',
      'Columns: Title, Type',
      'Grouped by: Status',
      'Statuses shown: In progress, Closed',
    ])
    expect(
      templateSummary(board({ columns: ['title'], visibleStatuses: [], groupBy: '' }), (f) => f),
    ).toEqual(['Type of view: Board', 'No filters', 'Not sorted', 'Columns: title'])
  })
})
