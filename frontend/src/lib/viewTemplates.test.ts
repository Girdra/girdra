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

describe('modèles de vue', () => {
  it('reconnaît les modèles et ignore ceux archivés', () => {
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

  it('garde tel quel ce qui ne dépend pas de la liste', () => {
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

  it('retrouve les champs par nom et type, retire les autres et les signale', () => {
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
    expect(dropped).toEqual(['champ « Lot »'])
  })

  it('ne garde que les statuts qui existent dans la liste cible', () => {
    const state = withFilterExpression(board({ visibleStatuses: ['Non commencé', 'To deploy'] }), {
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
      targetStatuses: ['Non commencé', 'En cours'],
    })
    expect(adapted.visibleStatuses).toEqual(['Non commencé'])
    expect(adapted.filters).toEqual([{ field: 'type', operator: 'in', values: ['Bug'] }])
    expect(dropped).toEqual(['statut « To deploy »'])
  })

  it('résume en clair ce que le modèle va garder', () => {
    const labels: Record<string, string> = {
      title: 'Titre',
      type: 'Type',
      status: 'Statut',
      publicId: 'Identifiant',
      completedAt: 'Date d’achèvement',
    }
    const state = withFilterExpression(
      board({
        columns: ['title', 'type'],
        sorts: [{ field: 'publicId', direction: 'desc' }],
        groupBy: 'status',
        visibleStatuses: ['En cours', 'Clôturé'],
      }),
      {
        kind: 'group',
        logic: 'or',
        children: [
          { kind: 'filter', field: 'completedAt', operator: 'newer-than-days', values: ['1'] },
          { kind: 'filter', field: 'status', operator: 'in', values: ['En cours'] },
        ],
      },
    )
    expect(templateSummary(state, (field) => labels[field] ?? field)).toEqual([
      'Type de vue : Board',
      'Filtres (2) : Date d’achèvement, Statut',
      'Tri : Identifiant décroissant',
      'Colonnes : Titre, Type',
      'Regroupement : Statut',
      'Statuts affichés : En cours, Clôturé',
    ])
    expect(
      templateSummary(board({ columns: ['title'], visibleStatuses: [], groupBy: '' }), (f) => f),
    ).toEqual(['Type de vue : Board', 'Aucun filtre', 'Aucun tri', 'Colonnes : title'])
  })
})
