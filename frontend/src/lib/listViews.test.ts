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
  item('Canapé', { status: 'à acheter', order: 3, dueAt: '2026-03-10T00:00:00Z' }),
  item('Lampe', { status: 'terminé', order: 1, type: 'achat', dueAt: '2026-01-05T23:30:00Z' }),
  item('Étagère', { status: 'à acheter', order: 2 }),
  item('Tapis', { order: 4, dueAt: '2026-02-01T08:00:00Z' }),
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

  it('trie par ordre de liste par défaut', () => {
    expect(titles()).toEqual(['Lampe', 'Étagère', 'Canapé', 'Tapis'])
  })

  it('filtre par statut parmi plusieurs valeurs et par recherche', () => {
    const state = defaultViewState('table')
    state.filters = [{ field: 'status', operator: 'in', values: ['à acheter', 'terminé'] }]
    expect(titles(state)).toEqual(['Lampe', 'Étagère', 'Canapé'])
    expect(titles(state, 'ÉTAG')).toEqual(['Étagère'])
  })

  it('recherche un élément par PublicID sans tenir compte de la casse ni du tiret', () => {
    const identified = item('cible', { publicId: 'HS-394', title: 'Réviser le dossier' })
    const state = defaultViewState('table')
    expect(applyViewState([identified], state, 'hs-394').map(({ id }) => id)).toEqual(['cible'])
    expect(applyViewState([identified], state, 'hs394').map(({ id }) => id)).toEqual(['cible'])
    expect(applyViewState([identified], state, 'HS-394').map(({ id }) => id)).toEqual(['cible'])
  })

  it('combine les filtres en ET', () => {
    const state = defaultViewState('table')
    state.filters = [
      { field: 'status', operator: 'in', values: ['à acheter'] },
      { field: 'title', operator: 'contains', values: ['can'] },
    ]
    expect(titles(state)).toEqual(['Canapé'])
  })

  it('combine les filtres en OU et ignore les filtres incomplets', () => {
    const state = defaultViewState('table')
    state.filterLogic = 'or'
    state.filters = [
      { field: 'status', operator: 'in', values: ['terminé'] },
      { field: 'title', operator: 'contains', values: ['can'] },
    ]
    expect(titles(state)).toEqual(['Lampe', 'Canapé'])

    state.filters.push({ field: 'title', operator: 'contains', values: [''] })
    expect(titles(state)).toEqual(['Lampe', 'Canapé'])

    state.filters = [{ field: 'status', operator: 'in', values: [] }]
    expect(titles(state)).toEqual(['Lampe', 'Étagère', 'Canapé', 'Tapis'])
  })

  it('respecte les parenthèses des groupes imbriqués dans une expression mixte', () => {
    const values = [
      item('ancien actif', {
        status: 'En cours',
        completedAt: '2026-05-05T12:00:00Z',
        dueAt: '2026-05-11T00:00:00Z',
      }),
      item('à faire sans échéance', { status: 'À faire' }),
      item('récent actif sans échéance', {
        status: 'En cours',
        completedAt: '2026-05-09T12:00:00Z',
      }),
      item('à faire avec échéance', { status: 'À faire', dueAt: '2026-05-11T00:00:00Z' }),
    ]
    const statusActive = {
      kind: 'filter' as const,
      field: 'status',
      operator: 'in',
      values: ['En cours'],
    }
    const statusTodo = {
      kind: 'filter' as const,
      field: 'status',
      operator: 'in',
      values: ['À faire'],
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
    ).toEqual(['ancien actif', 'à faire sans échéance'])
  })

  it('ignore les groupes vides et les conditions incomplètes dans une expression', () => {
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

    expect(titles(state)).toEqual(['Lampe', 'Étagère', 'Canapé', 'Tapis'])
  })

  it('filtre une date d’achèvement ancienne ET un statut actif, puis peut basculer en OU', () => {
    const values = [
      item('ancien actif', { status: 'En cours', completedAt: '2026-05-05T12:00:00Z' }),
      item('récent actif', { status: 'En cours', completedAt: '2026-05-09T12:00:00Z' }),
      item('ancien terminé', { status: 'Terminé', completedAt: '2026-05-01T12:00:00Z' }),
      item('récent terminé', { status: 'Terminé', completedAt: '2026-05-09T12:00:00Z' }),
    ]
    const state = defaultViewState('table')
    state.filters = [
      { field: 'completedAt', operator: 'older-than-days', values: ['3'] },
      { field: 'status', operator: 'in', values: ['En cours'] },
    ]
    const now = new Date('2026-05-10T12:00:00Z')

    expect(applyViewState(values, state, '', {}, now).map((entry) => entry.id)).toEqual([
      'ancien actif',
    ])

    state.filterLogic = 'or'
    expect(applyViewState(values, state, '', {}, now).map((entry) => entry.id)).toEqual([
      'ancien actif',
      'récent actif',
      'ancien terminé',
    ])
  })

  it('trie sur plusieurs champs et place les valeurs vides en dernier dans les deux sens', () => {
    const state = defaultViewState('table')
    state.sorts = [{ field: 'dueAt', direction: 'asc' }]
    expect(titles(state)).toEqual(['Lampe', 'Tapis', 'Canapé', 'Étagère'])
    state.sorts = [{ field: 'dueAt', direction: 'desc' }]
    expect(titles(state)).toEqual(['Canapé', 'Tapis', 'Lampe', 'Étagère'])
    state.sorts = [
      { field: 'status', direction: 'asc' },
      { field: 'title', direction: 'desc' },
    ]
    expect(titles(state)).toEqual(['Étagère', 'Canapé', 'Lampe', 'Tapis'])
  })

  it('trie numériquement sur l’identifiant Girdra et garde les identifiants absents ou invalides à la fin', () => {
    const itemsWithPublicIDs = [
      item('HS-10', { publicId: 'HS-10' }),
      item('HS-2', { publicId: 'HS-2' }),
      item('sans identifiant'),
      item('HS-9', { publicId: 'HS-9' }),
      item('JWT-12', { publicId: 'JWT-12' }),
      item('JWT-2', { publicId: 'JWT-2' }),
      item('identifiant invalide', { publicId: 'HS-invalide' }),
    ]
    const state = defaultViewState('table')
    state.sorts = [{ field: 'publicId', direction: 'asc' }]
    expect(applyViewState(itemsWithPublicIDs, state).map((entry) => entry.id)).toEqual([
      'HS-2',
      'HS-9',
      'HS-10',
      'JWT-2',
      'JWT-12',
      'sans identifiant',
      'identifiant invalide',
    ])

    state.sorts[0]!.direction = 'desc'
    expect(applyViewState(itemsWithPublicIDs, state).map((entry) => entry.id)).toEqual([
      'JWT-12',
      'JWT-2',
      'HS-10',
      'HS-9',
      'HS-2',
      'sans identifiant',
      'identifiant invalide',
    ])
  })

  it('utilise le titre et le statut de la source métier quand ils existent', () => {
    const linked = item('brut', { title: 'brut', status: 'brut' })
    linked.source = { available: true, title: 'Fauteuil', status: 'commandé' }
    const state = defaultViewState('table')
    state.filters = [{ field: 'status', operator: 'in', values: ['commandé'] }]
    expect(applyViewState([linked], state).map((entry) => entry.id)).toEqual(['brut'])
  })

  it('filtre hiérarchiquement, y compris tous les descendants', () => {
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

describe('filtres d’échéance', () => {
  const lampe = items[1]!
  it('compare des jours UTC, sans décalage de fuseau', () => {
    // 2026-01-05T23:30:00Z reste le 5 janvier quel que soit le fuseau du navigateur.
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

  it('distingue échéance vide et renseignée', () => {
    expect(matchesFilter(items[2]!, { field: 'dueAt', operator: 'empty', values: [] })).toBe(true)
    expect(matchesFilter(items[2]!, { field: 'dueAt', operator: 'not-empty', values: [] })).toBe(
      false,
    )
    expect(
      matchesFilter(items[2]!, { field: 'dueAt', operator: 'before', values: ['2030-01-01'] }),
    ).toBe(false)
  })
})

describe('filtres de date d’achèvement', () => {
  const now = new Date('2026-05-10T12:00:00Z')
  const completed = item('done', { completedAt: '2026-05-07T12:00:00Z' })
  const incomplete = item('open')

  it('compare les jours absolus en UTC', () => {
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

  it('compare les durées écoulées strictement et exclut les items non achevés', () => {
    const older = { field: 'completedAt', operator: 'older-than-days', values: ['3'] }
    const newer = { field: 'completedAt', operator: 'newer-than-days', values: ['4'] }
    expect(matchesFilter(completed, older, [], now)).toBe(false)
    expect(matchesFilter(completed, newer, [], now)).toBe(true)
    expect(matchesFilter(incomplete, older, [], now)).toBe(false)
    expect(matchesFilter(incomplete, newer, [], now)).toBe(false)
  })

  it('détecte les filtres complets et ne réutilise pas une date absolue comme nombre de jours', () => {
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

  it('réévalue les filtres relatifs avec le temps fourni', () => {
    const state = defaultViewState('calendar')
    state.filters = [{ field: 'completedAt', operator: 'older-than-days', values: ['3'] }]
    expect(applyViewState([completed], state, '', {}, now)).toHaveLength(0)
    expect(
      applyViewState([completed], state, '', {}, new Date('2026-05-11T12:00:00Z')),
    ).toHaveLength(1)
  })
})

describe('filtres incomplets', () => {
  it('ne filtrent rien tant qu’aucune valeur n’est choisie', () => {
    const state = defaultViewState('table')
    state.filters = [
      { field: 'status', operator: 'in', values: [] },
      { field: 'title', operator: 'contains', values: ['  '] },
      { field: 'dueAt', operator: 'before', values: [''] },
    ]
    expect(applyViewState(items, state)).toHaveLength(items.length)
    expect(state.filters.map(isCompleteFilter)).toEqual([false, false, false])
  })

  it('ne sont jamais enregistrés dans la configuration', () => {
    const state = defaultViewState('table')
    state.filters = [
      { field: 'status', operator: 'in', values: [] },
      { field: 'status', operator: 'in', values: ['terminé'] },
      { field: 'dueAt', operator: 'empty', values: [] },
      { field: 'dueAt', operator: 'on', values: ['demain'] },
      { field: 'completedAt', operator: 'older-than-days', values: [''] },
    ]
    expect(configurationFromState('list-1', state).filters).toEqual([
      { field: 'status', operator: 'in', values: ['terminé'] },
      { field: 'dueAt', operator: 'empty', values: [] },
    ])
  })
})

describe('groupItems', () => {
  it('ne regroupe pas sans champ', () => {
    expect(groupItems(items, '')).toEqual([{ key: '', label: '', items }])
  })

  it('regroupe par statut avec « Sans statut » en dernier', () => {
    const groups = groupItems(applyViewState(items, defaultViewState('table')), 'status')
    expect(groups.map((group) => [group.label, group.items.length])).toEqual([
      ['à acheter', 2],
      ['terminé', 1],
      ['Sans statut', 1],
    ])
  })

  it('regroupe par type et par échéance chronologique', () => {
    expect(groupItems(items, 'type').map((group) => group.label)).toEqual(['achat', 'task'])
    expect(groupItems(items, 'dueAt').map((group) => group.key)).toEqual([
      '2026-01-05',
      '2026-02-01',
      '2026-03-10',
      '',
    ])
    expect(groupItems(items, 'dueAt').at(-1)?.label).toBe('Sans échéance')
  })

  it('regroupe les tags par ensemble canonique, sans tenir compte de l’ordre', () => {
    const field = {
      id: 'standard:tags:list-1',
      listId: 'list-1',
      name: 'Tags',
      type: 'tags',
      version: 1,
    }
    const tagged = [
      item('first', { fields: { [field.id]: { type: 'tags', options: ['Urgent', 'Maison'] } } }),
      item('permuted', { fields: { [field.id]: { type: 'tags', options: ['Maison', 'Urgent'] } } }),
      item('other', { fields: { [field.id]: { type: 'tags', options: ['Urgent'] } } }),
      item('empty', { fields: { [field.id]: { type: 'tags', options: [] } } }),
      item('unset'),
    ]

    const groups = groupItems(tagged, `field:${field.id}`, { fields: [field] })

    const groupsByLabel = new Map(groups.map((group) => [group.label, group]))
    expect(groupsByLabel.get('Maison, Urgent')?.items.map(({ id }) => id)).toEqual([
      'first',
      'permuted',
    ])
    expect(groupsByLabel.get('Urgent')?.items.map(({ id }) => id)).toEqual(['other'])
    expect(groupsByLabel.get('Sans tags')?.items.map(({ id }) => id)).toEqual(['empty', 'unset'])
  })

  it('regroupe et trie les priorités dans leur ordre standard', () => {
    const field = {
      id: 'standard:priority:list-1',
      listId: 'list-1',
      name: 'Priorité',
      type: 'select',
      provenance: 'standard:priority',
      options: ['Urgente', 'Haute', 'Normale', 'Basse'],
      version: 1,
    }
    const prioritized = [
      item('low', { fields: { [field.id]: { type: 'select', option: 'Basse' } } }),
      item('normal', { fields: { [field.id]: { type: 'select', option: 'Normale' } } }),
      item('high', { fields: { [field.id]: { type: 'select', option: 'Haute' } } }),
      item('urgent', { fields: { [field.id]: { type: 'select', option: 'Urgente' } } }),
      item('none'),
    ]
    const groups = groupItems(prioritized, `field:${field.id}`, { fields: [field] })
    expect(groups.map((group) => group.label)).toEqual([
      'Urgente',
      'Haute',
      'Normale',
      'Basse',
      'Sans priorité',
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

describe('configuration d’une vue', () => {
  it('aller-retour état ↔ configuration sans perte', () => {
    const state = defaultViewState('table')
    state.filters = [
      { field: 'status', operator: 'in', values: ['terminé'] },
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

  it('enregistre et restaure l’arborescence des groupes sans l’aplatir', () => {
    const state = defaultViewState('table')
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
    state.filters = filterLeaves(state.filterExpression)
    state.filterLogic = state.filterExpression.logic

    const config = configurationFromState('list-1', state)
    expect(config.filters).toEqual([])
    expect(config.filterExpression).toMatchObject({
      logic: 'or',
      groups: [{ id: 'group-1', logic: 'and', order: 1 }],
      filters: [
        { order: 0, field: 'status', operator: 'in', values: ['En cours'] },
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

  it('omet groupBy vide et reste valide pour l’API', () => {
    const config = configurationFromState('list-1', { ...defaultViewState('table'), groupBy: '' })
    expect('groupBy' in config).toBe(false)
  })

  it('masque les colonnes vides du Board par défaut et ne stocke que leur affichage', () => {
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

  it('rattrape une configuration incomplète ou inconnue', () => {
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

  it('détecte un changement par la clé d’état, pas par l’identité', () => {
    const state = defaultViewState('list')
    const copy = cloneState(state)
    expect(stateKey(copy)).toBe(stateKey(state))
    copy.filters.push({ field: 'title', operator: 'contains', values: ['x'] })
    expect(stateKey(copy)).not.toBe(stateKey(state))
  })
})

describe('onglets d’une liste', () => {
  it('place les vues épinglées avant les intégrées puis les vues ordonnées de la bonne liste', () => {
    const tabs = listViewTabs('list-1', [
      view('c', { order: 1 }),
      view('b', { pinned: true, order: 5 }),
      view('a', { pinned: true, order: 2 }),
      view('autre', { location: { level: 'list', id: 'list-2' } }),
      view('archivée', { archivedAt: '2026-01-01T00:00:00Z' }),
      view('sans-configuration', { configuration: undefined as unknown as ViewConfiguration }),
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

  it('déduit la liste d’une vue ancienne sans emplacement', () => {
    expect(viewListId(view('legacy'))).toBe('list-1')
    const multi = view('multi')
    multi.configuration = { ...multi.configuration!, listIds: ['a', 'b'] }
    expect(viewListId(multi)).toBe('')
    expect(listViewTabs('list-1', [view('legacy')]).map((tab) => tab.id)).toContain('legacy')
  })

  it('ouvre la vue par défaut, la plus ancienne en cas de doublon, sinon Liste', () => {
    const tabs = listViewTabs('list-1', [
      view('x', { default: true, order: 2 }),
      view('y', { default: true, order: 1 }),
    ])
    expect(defaultTabId(tabs)).toBe('y')
    expect(defaultTabId(listViewTabs('list-1', []))).toBe(builtinViewId('list', 'list-1'))
  })

  it('remplace les onglets intégrés par leurs vues standards persistées sans doublon', () => {
    const list = view(standardViewId('list', 'list-1'), {
      name: 'Liste',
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

  it('ne prend pas une vue personnalisée nommée comme une vue standard pour cette identité', () => {
    const customList = view('custom-list-name', { name: 'Liste' })
    const tabs = listViewTabs('list-1', [customList])
    expect(tabs.find((tab) => tab.id === customList.id)?.standard).toBe(false)
    expect(tabs.find((tab) => tab.id === builtinViewId('list', 'list-1'))?.builtin).toBe(true)
  })

  it('ne montre que les vues partagées quand seules des vues le sont', () => {
    const shared = view('shared', { name: 'Devis' })
    const tabs = listViewTabs('list-1', [shared], { builtin: false })
    expect(tabs.map((tab) => tab.id)).toEqual(['shared'])
    expect(defaultTabId(tabs)).toBe('shared')
  })
})

describe('valeurs distinctes', () => {
  it('liste les statuts et types utilisés, triés, sans vide', () => {
    expect(distinctValues(items, 'status')).toEqual(['à acheter', 'terminé'])
    expect(distinctValues(items, 'type')).toEqual(['achat', 'task'])
  })
})

describe('groupItems selon le workflow', () => {
  const todo = item('t', { status: 'À faire' })
  const doing = item('d', { status: 'En cours' })
  const done = item('f', { status: 'Terminé' })
  const legacy = item('l', { status: 'Autre' })
  const none = item('n')

  it('suit l’ordre du workflow plutôt que l’alphabet, les statuts inconnus puis « sans statut » à la fin', () => {
    const groups = groupItems([done, none, legacy, doing, todo], 'status', {
      statusOrder: ['À faire', 'En cours', 'Terminé'],
    })
    expect(groups.map((group) => group.label)).toEqual([
      'À faire',
      'En cours',
      'Terminé',
      'Autre',
      'Sans statut',
    ])
  })

  it('affiche les statuts vides demandés, pour pouvoir y déposer un élément', () => {
    const groups = groupItems([todo], 'status', {
      statusOrder: ['À faire', 'En cours', 'Terminé'],
      includeStatuses: ['À faire', 'En cours', 'Terminé'],
    })
    expect(groups.map((group) => [group.label, group.items.length])).toEqual([
      ['À faire', 1],
      ['En cours', 0],
      ['Terminé', 0],
    ])
  })

  it('n’ajoute pas de statuts vides pour un autre regroupement', () => {
    expect(
      groupItems([todo], 'type', { includeStatuses: ['En cours'] }).map((group) => group.key),
    ).toEqual(['task'])
  })
})

describe('filtres sur les champs personnalisés', () => {
  const withFields = [
    item('a', { fields: { prio: { type: 'select', option: 'Haute' } } }),
    item('b', {
      fields: {
        prio: { type: 'select', option: 'Basse' },
        note: { type: 'text', text: 'Appeler le syndic' },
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

  it('filtre un choix par valeurs', () => {
    expect(ids({ field: 'field:prio', operator: 'in', values: ['Haute'] })).toEqual(['a'])
    expect(ids({ field: 'field:prio', operator: 'in', values: ['Haute', 'Basse'] }).sort()).toEqual(
      ['a', 'b'],
    )
  })

  it('filtre un texte par fragment, sans tenir compte de la casse', () => {
    expect(ids({ field: 'field:note', operator: 'contains', values: ['SYNDIC'] })).toEqual(['b'])
  })

  it('filtre un choix multiple et une case à cocher', () => {
    expect(ids({ field: 'field:tags', operator: 'in', values: ['urgent'] })).toEqual(['c'])
    expect(ids({ field: 'field:done', operator: 'eq', values: ['true'] })).toEqual(['c'])
    expect(ids({ field: 'field:done', operator: 'eq', values: ['false'] }).sort()).toEqual([
      'a',
      'b',
      'd',
    ])
  })

  it('filtre le champ Tags indépendamment du type Choix multiples', () => {
    const withTags = [
      item('tagged', {
        fields: { 'standard:tags': { type: 'tags', options: ['Urgent', 'Maison'] } },
      }),
      item('multi', { fields: { choices: { type: 'multi-select', options: ['Urgent'] } } }),
      item('empty'),
    ]
    const state = defaultViewState('list')
    state.filters = [{ field: 'field:standard:tags', operator: 'in', values: ['Urgent'] }]
    expect(applyViewState(withTags, state).map((entry) => entry.id)).toEqual(['tagged'])
  })

  it('distingue renseigné et vide', () => {
    expect(ids({ field: 'field:prio', operator: 'empty', values: [] }).sort()).toEqual(['c', 'd'])
    expect(ids({ field: 'field:prio', operator: 'not-empty', values: [] }).sort()).toEqual([
      'a',
      'b',
    ])
  })

  it('compare les champs date personnalisés par jour UTC', () => {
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

  it('ignore un filtre sans valeur : il n’est ni appliqué ni enregistré', () => {
    const incomplete = { field: 'field:prio', operator: 'in', values: [] }
    expect(isCompleteFilter(incomplete)).toBe(false)
    expect(ids(incomplete)).toHaveLength(4)
    expect(isCompleteFilter({ field: 'field:prio', operator: 'empty', values: [] })).toBe(true)
  })

  it('propose des opérateurs adaptés au type du champ', () => {
    const operators = (type: string) =>
      filterOperatorsFor('field:x', { type }).map((entry) => entry.operator)
    expect(operators('select')).toEqual(['in', 'empty', 'not-empty'])
    expect(operators('text')).toEqual(['contains', 'empty', 'not-empty'])
    expect(operators('checkbox')).toEqual(['eq'])
    expect(operators('number')).toEqual(['eq', 'empty', 'not-empty'])
    expect(operators('date')).toEqual(['before', 'on', 'after', 'empty', 'not-empty'])
    expect(filterOperatorsFor('status').map((entry) => entry.operator)).toEqual(['in'])
  })

  it('lit les textes comparables d’une valeur', () => {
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

  it('« Assigné à moi » garde les éléments de la personne connectée et se retire', () => {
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

  it('ajoute le raccourci à des conditions en OU sans les remplacer', () => {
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

  it('filtre les éléments sans personne assignée', () => {
    const state = {
      ...defaultViewState('list'),
      filters: [{ field: 'assignees', operator: 'empty', values: [] }],
    }
    expect(applyViewState(assigned, state).map((item) => item.id)).toEqual(['c'])
  })
})
