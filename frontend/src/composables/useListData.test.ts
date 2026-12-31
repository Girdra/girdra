import { ref } from 'vue'
import { describe, expect, it } from 'vitest'
import type { OrganizationField, OrganizationItem, OrganizationList } from '@/lib/api'
import type { ViewState } from '@/lib/listViews'
import { useListData } from './useListData'

const list = {
  id: 'l1',
  name: 'Maison',
  domain: 'tasks',
  statuses: [
    { id: '1', name: 'À faire', group: 'active' },
    { id: '2', name: 'Terminé', group: 'done' },
  ],
} as unknown as OrganizationList
const item = (id: string, status: string, type = 'task'): OrganizationItem => ({
  id,
  listId: 'l1',
  type,
  title: `Titre ${id}`,
  description: '',
  status,
  order: 1,
  version: 1,
})
const state = (extra: Partial<ViewState> = {}): ViewState =>
  ({
    kind: 'list',
    columns: ['title', 'status', 'field:gone'],
    filters: [],
    sorts: [],
    groupBy: 'status',
    density: 'comfortable',
    ...extra,
  }) as unknown as ViewState

function setup(viewState = state()) {
  const selectedListId = ref('l1')
  const selectedItemId = ref('b')
  const search = ref('')
  const items = ref({ l1: [item('a', 'À faire'), item('b', 'Terminé', 'bug')] })
  const viewStateRef = ref(viewState)
  const fields = ref<OrganizationField[]>([
    { id: 'f1', listId: 'l1', name: 'Budget', type: 'amount', version: 1 },
  ])
  const data = useListData({
    list: () => list,
    items,
    fields,
    selectedListId,
    selectedItemId,
    viewState: viewStateRef,
    search,
  })
  return { ...data, items, selectedListId, selectedItemId, search, viewState: viewStateRef }
}

describe('useListData', () => {
  it('conserve la fiche sélectionnée quand la recherche ou les filtres masquent sa ligne', () => {
    expect(setup().selectedItem.value?.id).toBe('b')
    const data = setup()
    data.search.value = 'introuvable'
    expect(data.activeItems.value).toEqual([])
    expect(data.selectedItem.value?.id).toBe('b')
    data.search.value = ''
    data.viewState.value = state({
      filters: [{ field: 'status', operator: 'in', values: ['À faire'] }],
    })
    expect(data.activeItems.value.map((entry) => entry.id)).toEqual(['a'])
    expect(data.selectedItem.value?.id).toBe('b')
    data.viewState.value = state()
    expect(data.selectedItem.value?.id).toBe('b')
  })

  it('efface la fiche si l’item est archivé ou si la liste change', () => {
    const data = setup()
    data.items.value = { l1: [item('a', 'À faire'), item('b', 'Terminé', 'bug')] }
    data.items.value.l1 = data.items.value.l1.filter((entry) => entry.id !== 'b')
    expect(data.selectedItem.value).toBeUndefined()
    data.items.value = { l1: [item('b', 'Terminé', 'bug')] }
    data.selectedListId.value = 'l2'
    expect(data.selectedItem.value).toBeUndefined()
  })

  it('groupe par statut, avec les statuts vides de la liste', () => {
    const groups = setup().groupedItems.value
    expect(groups.map((group) => group.label)).toEqual(['À faire', 'Terminé'])
  })

  it('ignore une colonne de champ archivé depuis l’enregistrement de la vue', () => {
    expect(setup().visibleColumns.value).toEqual(['title', 'status'])
  })

  it('propose les statuts et types présents dans la liste', () => {
    const data = setup()
    expect(data.statusChoices.value).toEqual(['À faire', 'Terminé'])
    expect(data.typeChoices.value).toEqual(['bug', 'task'])
  })

  it('fonde la lecture seule sur la capacité, pas sur la présence de statuts', () => {
    expect(setup().readonlyList.value).toBe(false)
    const projection = useListData({
      list: () => ({ ...list, capability: 'projected', statuses: [] }) as OrganizationList,
      items: ref({}),
      fields: ref([]),
      selectedListId: ref('l1'),
      selectedItemId: ref(''),
      viewState: ref(state()),
      search: ref(''),
    })
    expect(projection.readonlyList.value).toBe(true)
    const managedWithoutStatuses = useListData({
      list: () => ({ ...list, capability: 'managed', statuses: [] }) as OrganizationList,
      items: ref({}),
      fields: ref([]),
      selectedListId: ref('l1'),
      selectedItemId: ref(''),
      viewState: ref(state()),
      search: ref(''),
    })
    expect(managedWithoutStatuses.readonlyList.value).toBe(false)
  })

  it('un tri personnalisé désactive l’ordre manuel', () => {
    expect(setup().manualOrder.value).toBe(true)
    expect(
      setup(state({ sorts: [{ field: 'title', direction: 'asc' }] as never })).manualOrder.value,
    ).toBe(false)
  })
})
