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

describe('contrôles de vue', () => {
  it('masque les éléments terminés ou fermés selon les groupes de statuts', () => {
    const items = [item('a', 'À faire'), item('b', 'Terminé'), item('c', 'Annulé'), item('d', '')]
    const state = { ...defaultViewState('list'), hideClosed: true }
    const closedStatuses = ['Terminé', 'Annulé']
    expect(applyViewState(items, state, '', { closedStatuses }).map(({ id }) => id)).toEqual([
      'a',
      'd',
    ])
    expect(isClosedItem(item('e', '', { completedAt: '2026-01-01' }), closedStatuses)).toBe(true)
    expect(applyViewState(items, defaultViewState('list'), '', { closedStatuses })).toHaveLength(4)
  })

  it('trie au clic d’en-tête sans perdre le tri multiple', () => {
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

  it('ne propose jamais « Ordre » comme nouveau critère de tri', () => {
    expect(nextSortField([], ['order', 'title', 'status'])).toBe('title')
    expect(
      nextSortField([{ field: 'title', direction: 'asc' }], ['order', 'title']),
    ).toBeUndefined()
  })

  it('garde la valeur d’un filtre quand l’opérateur en attend une du même genre', () => {
    const filter = { field: 'dueAt', operator: 'before', values: ['2026-05-01'] }
    expect(withOperator(filter, 'after').values).toEqual(['2026-05-01'])
    expect(withOperator(filter, 'empty').values).toEqual([])
    expect(withOperator({ ...filter, operator: 'empty', values: [] }, 'on').values).toEqual([])
  })

  it('ignore les filtres incomplets pour « vue modifiée » et le compteur', () => {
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

  it('ne marque pas le mode OU comme modifié sans au moins deux filtres complétés', () => {
    const base = defaultViewState('list')
    const oneCondition = {
      ...base,
      filters: [{ field: 'status', operator: 'in', values: ['En cours'] }],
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

  it('retire la bonne condition au milieu d’un groupe imbriqué', () => {
    const state = defaultViewState('list')
    state.filterExpression = {
      kind: 'group',
      logic: 'or',
      children: [
        { kind: 'filter', field: 'status', operator: 'in', values: ['En cours'] },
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
      { field: 'status', operator: 'in', values: ['En cours'] },
      { field: 'completedAt', operator: 'older-than-days', values: ['3'] },
      { field: 'dueAt', operator: 'empty', values: [] },
    ]
    state.filterLogic = 'or'

    const updated = removeFilterAt(state, 1)
    expect(updated.filters).toEqual([
      { field: 'status', operator: 'in', values: ['En cours'] },
      { field: 'dueAt', operator: 'empty', values: [] },
    ])
    expect(updated.filterExpression.children[1]).toMatchObject({
      kind: 'group',
      logic: 'and',
      children: [{ kind: 'filter', field: 'dueAt', operator: 'empty', values: [] }],
    })
  })

  it('propose les statuts de la liste dans l’ordre du workflow, puis les autres', () => {
    expect(statusFilterChoices(['À faire', 'En cours', 'Terminé'], ['Ancien', 'Terminé'])).toEqual([
      'À faire',
      'En cours',
      'Terminé',
      'Ancien',
    ])
  })

  it('garde au moins une colonne de statut visible sur le Board', () => {
    const all = ['A', 'B', 'C']
    expect(toggleVisibleStatus(all, [], 'B', false)).toEqual(['A', 'C'])
    expect(toggleVisibleStatus(all, ['A', 'C'], 'B', true)).toEqual([])
    expect(toggleVisibleStatus(all, ['B'], 'B', false)).toEqual(['B'])
    expect(toggleVisibleStatus(all, ['C'], 'A', true)).toEqual(['A', 'C'])
  })

  it('ne propose que les réglages utiles au type de vue', () => {
    expect(viewControls('list')).toMatchObject({ group: true, density: true, children: true })
    expect(viewControls('board')).toMatchObject({
      group: false,
      density: false,
      boardColumns: true,
    })
    expect(viewControls('table').group).toBe(false)
  })

  it('le menu d’une vue active ou coupe l’enregistrement automatique', () => {
    const tab = {
      id: 'v',
      name: 'Vue',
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
    expect(entry(false)).toMatchObject({ label: 'Activer l’enregistrement automatique' })
    expect(entry(true)).toMatchObject({ label: 'Désactiver l’enregistrement automatique' })
    expect(entry(false, true)).toMatchObject({ disabled: true })
  })

  it('propose l’export CSV dans le menu des vues standard et personnalisées', () => {
    const tab = {
      id: 'v',
      name: 'Vue',
      kind: 'list' as const,
      icon: '',
      pinned: false,
      protected: false,
      isDefault: false,
      builtin: false,
    }
    expect(viewMenu(tab, { canLeft: false, canRight: false })[0]).toMatchObject({
      id: 'export',
      label: 'Exporter la vue en CSV',
    })
    expect(viewMenu({ ...tab, builtin: true }, { canLeft: false, canRight: false })).toEqual([
      expect.objectContaining({ id: 'export' }),
      expect.objectContaining({ id: 'save-template', label: 'Enregistrer comme modèle' }),
    ])
    expect(
      viewMenu(tab, { canLeft: false, canRight: false }).some(
        (entry) => entry.id === 'save-template',
      ),
    ).toBe(true)
  })

  it('partage une vue enregistrée, pas une vue intégrée', () => {
    const tab = {
      id: 'v',
      name: 'Vue',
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
    expect(share(false)).toMatchObject({ label: 'Partager avec un utilisateur…' })
    expect(share(false)).not.toHaveProperty('disabled')
    expect(share(true)).toBeUndefined()
  })
})
