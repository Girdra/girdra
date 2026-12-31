import { reactive, ref } from 'vue'
import { chooseField, fieldBy, fieldOptions } from '@/test/selectField'
import { DOMWrapper, enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '@/lib/api'
import { useWorkspace } from '@/composables/useWorkspace'
import ListsView from './ListsView.vue'

const {
  listOrganizationLists,
  listItemPrefixes,
  listOrganizationItems,
  listSavedViews,
  createSavedView,
  updateSavedView,
  archiveSavedView,
  routerReplace,
  routeQuery,
  listProductivityDashboards,
  updateOrganizationList,
  createOrganizationItem,
  listOrganizationFields,
  saveOrganizationList,
  saveOrganizationItem,
} = vi.hoisted(() => ({
  listOrganizationLists: vi.fn(),
  listItemPrefixes: vi.fn(),
  listOrganizationItems: vi.fn(),
  listSavedViews: vi.fn(),
  createSavedView: vi.fn(),
  updateSavedView: vi.fn(),
  archiveSavedView: vi.fn(),
  routerReplace: vi.fn(),
  routeQuery: { query: {} as Record<string, string> },
  listProductivityDashboards: vi.fn(),
  updateOrganizationList: vi.fn(),
  createOrganizationItem: vi.fn(),
  listOrganizationFields: vi.fn(),
  saveOrganizationList: vi.fn(),
  saveOrganizationItem: vi.fn(),
}))
vi.mock('@/lib/api', () => ({
  listItemPrefixes,
  createItemPrefix: vi.fn(),
  // Les items d'une liste allégée sont partiels : l'ouverture relit l'item complet.
  getOrganizationItem: vi.fn(async (id: string) => ({
    id,
    listId: 'list-1',
    type: 'task',
    title: 'Tâche liée',
    description: '',
    status: '',
    order: 1,
    version: 1,
    sourceRef: { domain: 'item', id: 'source-1' },
    source: { available: true },
  })),
  ApiError: class ApiError extends Error {
    constructor(
      message: string,
      readonly status: number,
    ) {
      super(message)
    }
  },
  api: {
    listOrganizationLists,
    listOrganizationItems,
    listSavedViews,
    createSavedView,
    updateSavedView,
    archiveSavedView,
    listProductivityDashboards,
    updateOrganizationList,
    createOrganizationItem,
    listOrganizationFields,
    saveOrganizationList,
    saveOrganizationItem,
  },
}))
vi.mock('vue-router', () => ({
  useRoute: () => routeQuery,
  useRouter: () => ({
    replace: routerReplace,
    resolve: (to: { path: string }) => ({ href: to.path, fullPath: to.path }),
  }),
}))
vi.mock('@/composables/useProductivityPreferences', () => ({
  useProductivityPreferences: () => ({
    isFavorite: () => false,
    toggleFavorite: vi.fn(),
    preferences: ref({ shortcutsEnabled: true }),
  }),
}))

const body = () => new DOMWrapper(document.body)
const openSettings = async (wrapper: ReturnType<typeof mount>) => {
  await wrapper
    .findAll('button')
    .find((button) => button.text().includes('Réglages'))!
    .trigger('click')
}

describe('ListsView', () => {
  afterEach(() => {
    document.body.innerHTML = ''
  })
  // Déclaré après le nettoyage du DOM : les hooks afterEach s'exécutent en pile, donc les composants
  // sont démontés avant que leurs fenêtres téléportées (reka-ui) disparaissent du body.
  enableAutoUnmount(afterEach)

  beforeEach(() => {
    listOrganizationLists.mockReset()
    listItemPrefixes.mockReset().mockResolvedValue(['HS'])
    listOrganizationItems.mockReset()
    listSavedViews.mockReset().mockResolvedValue([])
    listProductivityDashboards.mockReset().mockResolvedValue([])
    updateOrganizationList.mockReset()
    createOrganizationItem.mockReset()
    listOrganizationFields.mockReset().mockResolvedValue([])
    createSavedView.mockReset().mockResolvedValue({ id: 'view-1', name: 'Achats — tableau' })
    updateSavedView.mockReset()
    archiveSavedView.mockReset()
    routerReplace.mockReset()
    routeQuery.query = reactive({})
    saveOrganizationList.mockReset()
    saveOrganizationItem.mockReset()
    const workspace = useWorkspace()
    workspace.spaces.value = []
    workspace.folders.value = []
    workspace.lists.value = []
    workspace.notice.value = ''
  })

  it('affiche un item lié sans le recopier dans sa liste', async () => {
    listOrganizationLists.mockResolvedValue([
      { id: 'list-1', name: 'Tâches', domain: 'tasks', description: '', visibility: 'private' },
    ])
    listOrganizationItems.mockResolvedValue([
      {
        id: 'item-1',
        listId: 'list-1',
        title: 'Tâche liée',
        sourceRef: { domain: 'item', id: 'source-task' },
        source: {
          available: true,
          listId: 'source-list',
          itemId: 'source-task',
          title: 'Tâche liée',
        },
      },
    ])
    const wrapper = mount(ListsView, {
      global: {
        stubs: {
          RouterLink: {
            props: ['to'],
            template:
              '<a :href="typeof to === \'string\' ? to : to.path" :data-query="JSON.stringify(typeof to === \'string\' ? {} : to.query)"><slot /></a>',
          },
        },
      },
    })

    await flushPromises()

    expect(wrapper.text()).toContain('Tâche liée')
    const link = wrapper.find('a[href="/listes"]')
    expect(link.exists()).toBe(true)
    expect(link.attributes('data-query')).toBe('{"listId":"source-list","item":"source-task"}')
    for (const name of ['Tableau', 'Liste']) {
      await wrapper
        .findAll('[role="tab"]')
        .find((tab) => tab.text() === name)!
        .trigger('click')
      expect(
        wrapper
          .findAll('a')
          .some(
            (anchor) =>
              anchor.text() === 'Tâche liée' &&
              anchor.attributes('data-query') === '{"listId":"source-list","item":"source-task"}',
          ),
      ).toBe(true)
    }
  })

  it('sélectionne et ouvre l’item demandé dans la liste après le chargement', async () => {
    routeQuery.query = { listId: 'list-1', view: 'saved-board', item: 'item-1' }
    listOrganizationLists.mockResolvedValue([
      {
        id: 'list-1',
        name: 'Projets',
        domain: 'tasks',
        visibility: 'private',
        commands: null,
        sharedWith: null,
        statuses: null,
        statusSets: [{ id: 'workflow', name: 'Workflow', statuses: null }],
      },
    ])
    listOrganizationItems.mockResolvedValue([
      {
        id: 'item-1',
        listId: 'list-1',
        type: 'task',
        title: 'Tâche liée',
        version: 1,
        sourceRef: { domain: 'item', id: 'source-1' },
        source: { available: true },
      },
    ])
    listSavedViews.mockResolvedValue([
      {
        id: 'saved-board',
        name: 'Board sauvegardé',
        version: 1,
        location: { level: 'list', id: 'list-1' },
        configuration: {
          kind: 'board',
          listIds: ['list-1'],
          columns: [],
          filters: [],
          sorts: [],
          density: 'comfortable',
        },
      },
    ])

    const wrapper = mount(ListsView)
    await flushPromises()

    expect(wrapper.text()).toContain('Tâche liée')
    expect(document.body.querySelector('[role="dialog"]')?.textContent).toContain(
      'Détail de l’élément',
    )
    expect(wrapper.text()).not.toContain('Impossible de charger')
    expect(wrapper.get('[role="tab"][aria-selected="true"]').text()).toContain('Board sauvegardé')
  })

  it('affiche un état vide générique', async () => {
    listOrganizationLists.mockResolvedValue([
      { id: 'list-1', name: 'Tâches', domain: 'tasks', visibility: 'private' },
    ])
    listOrganizationItems.mockResolvedValue([])
    const wrapper = mount(ListsView)
    await flushPromises()

    expect(wrapper.text()).toContain('Aucun élément.')
  })

  it('affiche les vues de la liste en onglets et ouvre la vue par défaut', async () => {
    listOrganizationLists.mockResolvedValue([
      { id: 'list-1', name: 'Achats', domain: 'purchases', description: '', visibility: 'private' },
      { id: 'list-2', name: 'Autre', domain: 'purchases', description: '', visibility: 'private' },
    ])
    listOrganizationItems.mockResolvedValue([
      { id: 'item-1', listId: 'list-1', title: 'Canapé', status: 'à acheter', order: 1 },
    ])
    const view = (id: string, name: string, listId: string, extra = {}) => ({
      id,
      name,
      version: 1,
      location: { level: 'list', id: listId },
      configuration: {
        kind: 'table',
        listIds: [listId],
        columns: [{ field: 'title' }],
        filters: [],
        sorts: [],
        density: 'comfortable',
      },
      ...extra,
    })
    listSavedViews.mockResolvedValue([
      view('view-a', 'Épinglée', 'list-1', { pinned: true, order: 2 }),
      view('view-b', 'Par défaut', 'list-1', { default: true, order: 1 }),
      view('view-c', 'Autre liste', 'list-2'),
    ])
    const wrapper = mount(ListsView)
    await flushPromises()
    const tabs = wrapper.findAll('[role="tab"]').map((tab) => tab.text())
    expect(tabs).toEqual(['Épinglée', 'Liste', 'Board', 'Tableau', 'Par défaut'])
    const selected = wrapper.get('[role="tab"][aria-selected="true"]')
    expect(selected.text()).toBe('Par défaut')
    // colonne du titre + colonne des actions (« ⋯ »)
    expect(wrapper.findAll('thead th')).toHaveLength(2)
    // Sans arborescence chargée, l'adresse historique `/listes?listId=` reste utilisée.
    expect(routerReplace).toHaveBeenCalledWith({
      path: '/listes',
      query: expect.objectContaining({ listId: 'list-1', view: 'view-b' }),
    })
  })

  it('rend les vues Cartes et Calendrier avec un lien vers la source générique', async () => {
    listOrganizationLists.mockResolvedValue([
      { id: 'list-1', name: 'Tâches', domain: 'tasks', description: '', visibility: 'private' },
    ])
    listOrganizationItems.mockResolvedValue([
      {
        id: 'item-1',
        listId: 'list-1',
        title: 'Fauteuil',
        sourceRef: { domain: 'item', id: 'source-1' },
        source: { available: true, title: 'Fauteuil', date: '2026-01-01T00:00:00Z' },
      },
    ])
    const persisted = (id: string, name: string, kind: string) => ({
      id,
      name,
      version: 1,
      location: { level: 'list', id: 'list-1' },
      configuration: {
        kind,
        listIds: ['list-1'],
        columns: [{ field: 'title' }, { field: 'status' }, { field: 'dueAt' }],
        filters: [],
        sorts: [],
        density: 'comfortable',
      },
    })
    listSavedViews.mockResolvedValue([
      persisted('cards', 'Cartes', 'cards'),
      persisted('calendar', 'Échéances', 'calendar'),
    ])
    const wrapper = mount(ListsView, {
      global: {
        stubs: { RouterLink: { props: ['to'], template: '<a :href="to.path"><slot /></a>' } },
      },
    })
    await flushPromises()
    for (const name of ['Cartes', 'Échéances']) {
      await wrapper
        .findAll('[role="tab"]')
        .find((tab) => tab.text() === name)!
        .trigger('click')
      expect(wrapper.find('section[aria-live="polite"] a[href="/listes"]').exists()).toBe(true)
    }
  })

  it('désactive le lien générique quand sa source est archivée', async () => {
    listOrganizationLists.mockResolvedValue([
      { id: 'list-1', name: 'Tâches', domain: 'tasks', description: '', visibility: 'private' },
    ])
    listOrganizationItems.mockResolvedValue([
      {
        id: 'item-1',
        listId: 'list-1',
        title: 'Fauteuil',
        sourceRef: { domain: 'item', id: 'source-1' },
        source: { available: true, archived: true },
      },
    ])
    const wrapper = mount(ListsView)
    await flushPromises()
    expect(wrapper.text()).toContain('Source archivée')
    expect(wrapper.find('a[href="/listes?item=source-1"]').exists()).toBe(false)
  })

  it('filtre les items puis enregistre une nouvelle vue tableau rattachée à la liste', async () => {
    listOrganizationLists.mockResolvedValue([
      { id: 'list-1', name: 'Achats', domain: 'purchases', description: '', visibility: 'private' },
    ])
    listOrganizationItems.mockResolvedValue([
      { id: 'item-1', listId: 'list-1', title: 'Canapé', status: 'à acheter', order: 1 },
      { id: 'item-2', listId: 'list-1', title: 'Lampe', status: 'terminé', order: 2 },
    ])
    createSavedView.mockResolvedValue({
      id: 'view-new',
      name: 'Canapés',
      version: 1,
      location: { level: 'list', id: 'list-1' },
      configuration: {
        kind: 'table',
        listIds: ['list-1'],
        columns: [{ field: 'title' }],
        filters: [],
        sorts: [],
        density: 'comfortable',
      },
    })
    const wrapper = mount(ListsView, { attachTo: document.body })
    await flushPromises()
    await wrapper
      .findAll('[role="tab"]')
      .find((tab) => tab.text() === 'Tableau')!
      .trigger('click')
    await wrapper.get('input[placeholder="Rechercher"]').setValue('Canapé')
    expect(wrapper.findAll('tbody tr')).toHaveLength(1)
    expect(wrapper.text()).not.toContain('Vue modifiée')

    await wrapper
      .findAll('button')
      .find((button) => button.text().startsWith('Filtrer'))!
      .trigger('click')
    await flushPromises()
    await body()
      .findAll('button')
      .find((button) => button.text().includes('Ajouter un filtre'))!
      .trigger('click')
    await body().get('input[aria-label="Valeur du filtre 1"]').setValue('Canapé')
    expect(wrapper.text()).toContain('Vue modifiée')
    expect(wrapper.findAll('tbody tr')).toHaveLength(1)

    await wrapper
      .findAll('button')
      .find((button) => button.text().includes('Enregistrer comme nouvelle vue'))!
      .trigger('click')
    const dialog = document.body.querySelector(
      '[role="dialog"][aria-label="Enregistrer comme nouvelle vue"]',
    )!
    const nameField = dialog.querySelector<HTMLInputElement>('input')!
    expect(nameField.value).toBe('Tableau')
    nameField.value = 'Canapés'
    nameField.dispatchEvent(new Event('input'))
    await wrapper.vm.$nextTick()
    dialog.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
    await flushPromises()
    expect(createSavedView).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'Canapés',
        domain: 'follow_up_list',
        density: 'confortable',
        location: { level: 'list', id: 'list-1' },
        configuration: expect.objectContaining({
          kind: 'table',
          listIds: ['list-1'],
          density: 'comfortable',
          filters: [{ field: 'title', operator: 'contains', values: ['Canapé'] }],
        }),
      }),
    )
    expect(wrapper.get('[role="tab"][aria-selected="true"]').text()).toBe('Canapés')
    expect(wrapper.text()).not.toContain('Modifications non enregistrées')
  })

  it('ajoute rapidement un élément à la liste sélectionnée et ouvre son détail', async () => {
    listOrganizationLists.mockResolvedValue([
      {
        id: 'list-1',
        name: 'À faire',
        domain: 'purchases',
        description: '',
        visibility: 'private',
      },
    ])
    listOrganizationItems.mockResolvedValue([])
    createOrganizationItem.mockResolvedValue({
      id: 'item-new',
      listId: 'list-1',
      type: 'task',
      title: 'Réparer la porte',
    })
    const wrapper = mount(ListsView)
    await flushPromises()
    await wrapper.get('#quick-add-title').setValue('Réparer la porte')
    await wrapper.get('form[aria-label="Ajouter un élément"]').trigger('submit')
    await flushPromises()
    expect(createOrganizationItem).toHaveBeenCalledWith(
      'list-1',
      'task',
      'Réparer la porte',
      undefined,
      undefined,
    )
    expect(wrapper.text()).toContain('Élément ajouté.')
    expect(wrapper.text()).toContain('Détail de l’élément')
    expect(wrapper.text()).toContain('Réparer la porte')
  })

  it('présente des états erreur et vide', async () => {
    listOrganizationLists.mockRejectedValue(new Error('offline'))
    const wrapper = mount(ListsView)
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('Impossible de charger')

    listOrganizationLists.mockResolvedValue([])
    const empty = mount(ListsView)
    await flushPromises()
    expect(empty.text()).toContain('Aucune liste pour le moment')
  })

  it('ne plante pas sur une liste avec une relation générique incomplète', async () => {
    listOrganizationLists.mockResolvedValue([
      { id: 'list-1', name: 'Tâches', domain: 'tasks', visibility: 'shared' },
    ])
    listOrganizationItems.mockResolvedValue([
      { id: 'item-1', listId: 'list-1', sourceRef: { domain: 'item', id: 'missing' } },
    ])
    const wrapper = mount(ListsView)
    await flushPromises()

    expect(wrapper.text()).toContain('Tâches')
    expect(wrapper.text()).toContain('Source indisponible')
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('présente un état explicite si le chargement des items échoue', async () => {
    listOrganizationLists.mockResolvedValue([
      { id: 'budgets', name: 'Budgets', domain: 'budgets', visibility: 'shared' },
    ])
    listOrganizationItems.mockRejectedValue(new Error('offline'))
    const wrapper = mount(ListsView)
    await flushPromises()

    expect(wrapper.get('[role="alert"]').text()).toContain('Impossible de charger les éléments')
    expect(wrapper.text()).not.toContain('Chargement…')
  })

  it('ne charge que la liste active et laisse cette liste utilisable si une autre est en erreur', async () => {
    listOrganizationLists.mockResolvedValue([
      { id: 'list-1', name: 'Première', domain: 'tasks', visibility: 'private' },
      { id: 'list-2', name: 'Seconde', domain: 'tasks', visibility: 'private' },
    ])
    listOrganizationItems.mockImplementation((listId: string) =>
      listId === 'list-1'
        ? Promise.resolve([{ id: 'item-1', listId, title: 'Item visible', status: 'À faire' }])
        : Promise.reject(new Error('offline')),
    )
    const wrapper = mount(ListsView)
    await flushPromises()

    expect(listOrganizationItems).toHaveBeenCalledTimes(1)
    expect(listOrganizationItems).toHaveBeenCalledWith('list-1', false, { summary: true })
    expect(wrapper.text()).toContain('Item visible')
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('réessaie la liste active sans fermer le brouillon ni perdre son emplacement', async () => {
    const item = {
      id: 'item-1',
      listId: 'list-1',
      type: 'task',
      title: 'Titre initial',
      status: 'À faire',
      order: 1,
      version: 1,
    }
    routeQuery.query = reactive({ listId: 'list-1' })
    listOrganizationLists.mockResolvedValue([
      { id: 'list-1', name: 'Première', domain: 'tasks', visibility: 'private' },
    ])
    listOrganizationItems
      .mockResolvedValueOnce([item])
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce([item])

    const wrapper = mount(ListsView)
    await flushPromises()
    routeQuery.query.item = item.id
    await flushPromises()
    await body().get('#item-title').setValue('Brouillon non enregistré')

    const listScreen = wrapper.findComponent({ name: 'ListScreen' })
    await listScreen.props('reload')(true)
    await flushPromises()

    expect(wrapper.get('[role="alert"]').text()).toContain(
      'Impossible de charger les éléments de cette liste.',
    )
    expect(routeQuery.query.listId).toBe('list-1')
    expect((body().get('#item-title').element as HTMLInputElement).value).toBe(
      'Brouillon non enregistré',
    )

    const retry = wrapper.findAll('button').find((button) => button.text().includes('Réessayer'))
    expect(retry).toBeDefined()
    await retry!.trigger('click')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(routeQuery.query.listId).toBe('list-1')
    expect((body().get('#item-title').element as HTMLInputElement).value).toBe(
      'Brouillon non enregistré',
    )
  })

  it('ignore la réponse des items d’une liste quittée pendant une navigation rapide', async () => {
    listOrganizationLists.mockResolvedValue([
      { id: 'list-1', name: 'Première', domain: 'tasks', visibility: 'private' },
      { id: 'list-2', name: 'Seconde', domain: 'tasks', visibility: 'private' },
    ])
    let resolveSecond!: (items: unknown[]) => void
    listOrganizationItems.mockImplementation((listId: string) => {
      if (listId === 'list-2')
        return new Promise((resolve) => {
          resolveSecond = resolve
        })
      return Promise.resolve([{ id: 'item-1', listId, title: 'Item initial', status: 'À faire' }])
    })
    const wrapper = mount(ListsView)
    await flushPromises()
    routeQuery.query.listId = 'list-2'
    await wrapper.vm.$nextTick()
    routeQuery.query.listId = 'list-1'
    resolveSecond([{ id: 'item-2', listId: 'list-2', title: 'Réponse obsolète' }])
    await flushPromises()

    expect(listOrganizationItems).toHaveBeenCalledTimes(3)
    expect(wrapper.text()).toContain('Item initial')
    expect(wrapper.text()).not.toContain('Réponse obsolète')
  })

  it('configure une commande typée et son raccourci', async () => {
    const list = {
      id: 'list-1',
      name: 'Achats',
      domain: 'purchases',
      description: '',
      visibility: 'private' as const,
      commands: [],
      version: 4,
    }
    listOrganizationLists.mockResolvedValue([list])
    listOrganizationItems.mockResolvedValue([])
    updateOrganizationList.mockImplementation((_current, commands) =>
      Promise.resolve({ ...list, commands, version: 5 }),
    )
    const wrapper = mount(ListsView, { attachTo: document.body })
    await flushPromises()
    await openSettings(wrapper)
    await body()
      .findAll('button')
      .find((button) => button.text().includes('Ajouter une commande'))!
      .trigger('click')
    await body().get('form[aria-label="Configurer une commande"] input').setValue('Créer tâche')
    await chooseField(wrapper, 'Action autorisée', 'create-item')
    await body().get('input[placeholder="ex. tâche"]').setValue('task')
    await body().get('input[placeholder="Alt+N"]').setValue('Alt+N')
    await body().get('form[aria-label="Configurer une commande"]').trigger('submit')
    await flushPromises()
    expect(updateOrganizationList).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'list-1', version: 4 }),
      [
        expect.objectContaining({
          label: 'Créer tâche',
          kind: 'create-item',
          itemType: 'task',
          shortcut: 'alt+n',
        }),
      ],
    )
    expect(body().text()).toContain('Créer tâche')
  })

  it('bloque une collision de raccourci entre listes', async () => {
    listOrganizationLists.mockResolvedValue([
      {
        id: 'list-1',
        name: 'Achats',
        domain: 'purchases',
        description: '',
        visibility: 'private',
        commands: [{ id: 'existing', label: 'Ouvrir', kind: 'open-list', shortcut: 'ctrl+k' }],
        version: 1,
      },
    ])
    listOrganizationItems.mockResolvedValue([])
    const wrapper = mount(ListsView, { attachTo: document.body })
    await flushPromises()
    await openSettings(wrapper)
    await body()
      .findAll('button')
      .find((button) => button.text().includes('Ajouter une commande'))!
      .trigger('click')
    await body().get('form[aria-label="Configurer une commande"] input').setValue('Autre commande')
    await body().get('input[placeholder="Alt+N"]').setValue('Ctrl+K')
    expect(body().text()).toContain('Ce raccourci est réservé')
    expect(body().get('form button[type="submit"]').attributes('disabled')).toBeDefined()
    expect(updateOrganizationList).not.toHaveBeenCalled()
  })

  it('recharge la version de liste après un conflit optimiste', async () => {
    const original = {
      id: 'list-1',
      name: 'Achats',
      domain: 'purchases',
      description: '',
      visibility: 'private',
      commands: [],
      capability: 'projected',
      version: 1,
    }
    const latest = {
      ...original,
      version: 2,
      commands: [{ id: 'other', label: 'Commande concurrente', kind: 'open-list' }],
    }
    listOrganizationLists.mockResolvedValueOnce([original]).mockResolvedValueOnce([latest])
    listOrganizationItems.mockResolvedValue([])
    updateOrganizationList.mockRejectedValue(new ApiError('stale', 409))
    const wrapper = mount(ListsView, { attachTo: document.body })
    await flushPromises()
    await openSettings(wrapper)
    await body()
      .findAll('button')
      .find((button) => button.text().includes('Ajouter une commande'))!
      .trigger('click')
    await body().get('form[aria-label="Configurer une commande"] input').setValue('Ma commande')
    await body().get('form[aria-label="Configurer une commande"]').trigger('submit')
    await flushPromises()
    expect(body().get('[role="alert"]').text()).toContain('modifiée ailleurs')
    expect(body().text()).toContain('Commande concurrente')
    expect(updateOrganizationList).toHaveBeenCalledWith(
      expect.objectContaining({ version: 1 }),
      expect.any(Array),
    )
  })

  const placedList = {
    id: 'list-1',
    name: 'Achats',
    domain: 'purchases',
    description: 'Suivi',
    visibility: 'private',
    icon: '',
    color: '',
    spaceId: 'home',
    folderId: 'achats',
    version: 1,
  }
  const placeInHierarchy = () => {
    const workspace = useWorkspace()
    workspace.spaces.value = [
      {
        id: 'home',
        ownerId: 'o',
        name: 'Maison',
        description: '',
        icon: '',
        color: '',
        order: 1,
        version: 1,
      },
    ]
    workspace.folders.value = [
      {
        id: 'achats',
        ownerId: 'o',
        spaceId: 'home',
        name: 'Achats et devis',
        icon: '',
        color: '',
        order: 1,
        version: 1,
      },
    ]
    workspace.lists.value = [placedList as never]
  }

  it('modifie le nom, la description, l’icône et la couleur de la liste', async () => {
    listOrganizationLists.mockResolvedValue([placedList])
    listOrganizationItems.mockResolvedValue([])
    placeInHierarchy()
    saveOrganizationList.mockResolvedValue({ ...placedList, name: 'Mes achats', version: 2 })
    const wrapper = mount(ListsView, { attachTo: document.body })
    await flushPromises()
    await wrapper
      .findAll('button')
      .find((button) => button.text().includes('Modifier la liste'))!
      .trigger('click')
    const name = document.body.querySelector<HTMLInputElement>('input[maxlength="80"]')!
    expect(name.value).toBe('Achats')
    name.value = 'Mes achats'
    name.dispatchEvent(new Event('input'))
    document.body
      .querySelector<HTMLInputElement>('input[name="hierarchy-color"][value="green"]')!
      .click()
    await wrapper.vm.$nextTick()
    document.body
      .querySelector('[role="dialog"] form')!
      .dispatchEvent(new Event('submit', { cancelable: true }))
    await flushPromises()
    expect(saveOrganizationList).toHaveBeenCalledWith(expect.objectContaining({ id: 'list-1' }), {
      name: 'Mes achats',
      description: 'Suivi',
      icon: '',
      color: 'green',
      slug: '',
    })
    expect(document.body.querySelector('[role="dialog"]')).toBeNull()
    wrapper.unmount()
  })

  it('recharge les listes sans écran de chargement quand l’arbre change', async () => {
    listOrganizationLists.mockResolvedValue([placedList])
    listOrganizationItems.mockResolvedValue([])
    const wrapper = mount(ListsView)
    await flushPromises()
    listOrganizationLists.mockResolvedValue([{ ...placedList, name: 'Achats renommés' }])
    window.dispatchEvent(new Event('girdra:workspace-changed'))
    await wrapper.vm.$nextTick()
    expect(wrapper.text()).not.toContain('Chargement…')
    await flushPromises()
    expect(wrapper.text()).toContain('Achats renommés')
    expect(listOrganizationItems).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it('n’affiche plus de puces ni de grille redondantes avec l’arbre de navigation', async () => {
    listOrganizationLists.mockResolvedValue([
      placedList,
      { ...placedList, id: 'list-2', name: 'Devis' },
    ])
    listOrganizationItems.mockResolvedValue([])
    const wrapper = mount(ListsView)
    await flushPromises()
    expect(wrapper.find('nav[aria-label="Listes disponibles"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('Ouvrir l’espace')
    expect(wrapper.findAll('h3')).toHaveLength(0)
  })

  it('range l’administration des commandes dans une fenêtre de réglages', async () => {
    listOrganizationLists.mockResolvedValue([placedList])
    listOrganizationItems.mockResolvedValue([])
    const wrapper = mount(ListsView, { attachTo: document.body })
    await flushPromises()
    expect(wrapper.text()).not.toContain('Commandes et raccourcis')
    await openSettings(wrapper)
    const dialog = document.body.querySelector(
      '[role="dialog"][aria-label="Réglages de la liste"]',
    )!
    expect(dialog.textContent).toContain('Commandes et raccourcis')
    expect(dialog.textContent).toContain('Achats')
    wrapper.unmount()
  })

  it('propose les types existants de la liste pour l’ajout rapide et préremplit le plus courant', async () => {
    listOrganizationLists.mockResolvedValue([placedList])
    listOrganizationItems.mockResolvedValue([
      { id: 'a', listId: 'list-1', title: 'A', type: 'bug' },
      { id: 'b', listId: 'list-1', title: 'B', type: 'task' },
    ])
    const wrapper = mount(ListsView)
    await flushPromises()
    expect(fieldOptions(wrapper, 'quick-add-type').map((option) => option.value)).toEqual([
      'bug',
      'task',
    ])
    expect(fieldBy(wrapper, 'quick-add-type').props('modelValue')).toBe('bug')
  })
})
