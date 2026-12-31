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
  // The items of a light list are partial: opening one reads the full item again.
  getOrganizationItem: vi.fn(async (id: string) => ({
    id,
    listId: 'list-1',
    type: 'task',
    title: 'Linked task',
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
    .find((button) => button.text().includes('Settings'))!
    .trigger('click')
}

describe('ListsView', () => {
  afterEach(() => {
    document.body.innerHTML = ''
  })
  // Declared after the DOM cleanup: afterEach hooks run as a stack, so the components are unmounted
  // before their teleported dialogs (reka-ui) disappear from the body.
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
    createSavedView.mockReset().mockResolvedValue({ id: 'view-1', name: 'Purchases — table' })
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

  it('shows a linked item without copying it into its list', async () => {
    listOrganizationLists.mockResolvedValue([
      { id: 'list-1', name: 'Tasks', domain: 'tasks', description: '', visibility: 'private' },
    ])
    listOrganizationItems.mockResolvedValue([
      {
        id: 'item-1',
        listId: 'list-1',
        title: 'Linked task',
        sourceRef: { domain: 'item', id: 'source-task' },
        source: {
          available: true,
          listId: 'source-list',
          itemId: 'source-task',
          title: 'Linked task',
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

    expect(wrapper.text()).toContain('Linked task')
    const link = wrapper.find('a[href="/lists"]')
    expect(link.exists()).toBe(true)
    expect(link.attributes('data-query')).toBe('{"listId":"source-list","item":"source-task"}')
    for (const name of ['Table', 'List']) {
      await wrapper
        .findAll('[role="tab"]')
        .find((tab) => tab.text() === name)!
        .trigger('click')
      expect(
        wrapper
          .findAll('a')
          .some(
            (anchor) =>
              anchor.text() === 'Linked task' &&
              anchor.attributes('data-query') === '{"listId":"source-list","item":"source-task"}',
          ),
      ).toBe(true)
    }
  })

  it('selects and opens the requested item in the list after the loading', async () => {
    routeQuery.query = { listId: 'list-1', view: 'saved-board', item: 'item-1' }
    listOrganizationLists.mockResolvedValue([
      {
        id: 'list-1',
        name: 'Projects',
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
        title: 'Linked task',
        version: 1,
        sourceRef: { domain: 'item', id: 'source-1' },
        source: { available: true },
      },
    ])
    listSavedViews.mockResolvedValue([
      {
        id: 'saved-board',
        name: 'Saved board',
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

    expect(wrapper.text()).toContain('Linked task')
    expect(document.body.querySelector('[role="dialog"]')?.textContent).toContain('Item details')
    expect(wrapper.text()).not.toContain('Could not load')
    expect(wrapper.get('[role="tab"][aria-selected="true"]').text()).toContain('Saved board')
  })

  it('shows a generic empty state', async () => {
    listOrganizationLists.mockResolvedValue([
      { id: 'list-1', name: 'Tasks', domain: 'tasks', visibility: 'private' },
    ])
    listOrganizationItems.mockResolvedValue([])
    const wrapper = mount(ListsView)
    await flushPromises()

    expect(wrapper.text()).toContain('No items.')
  })

  it('shows the views of the list as tabs and opens the default view', async () => {
    listOrganizationLists.mockResolvedValue([
      {
        id: 'list-1',
        name: 'Purchases',
        domain: 'purchases',
        description: '',
        visibility: 'private',
      },
      { id: 'list-2', name: 'Other', domain: 'purchases', description: '', visibility: 'private' },
    ])
    listOrganizationItems.mockResolvedValue([
      { id: 'item-1', listId: 'list-1', title: 'Sofa', status: 'to buy', order: 1 },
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
      view('view-a', 'Pinned', 'list-1', { pinned: true, order: 2 }),
      view('view-b', 'Default', 'list-1', { default: true, order: 1 }),
      view('view-c', 'Other list', 'list-2'),
    ])
    const wrapper = mount(ListsView)
    await flushPromises()
    const tabs = wrapper.findAll('[role="tab"]').map((tab) => tab.text())
    expect(tabs).toEqual(['Pinned', 'List', 'Board', 'Table', 'Default'])
    const selected = wrapper.get('[role="tab"][aria-selected="true"]')
    expect(selected.text()).toBe('Default')
    // title column + actions column (“⋯”)
    expect(wrapper.findAll('thead th')).toHaveLength(2)
    // Without a loaded tree, the historical address `/lists?listId=` is still used.
    expect(routerReplace).toHaveBeenCalledWith({
      path: '/lists',
      query: expect.objectContaining({ listId: 'list-1', view: 'view-b' }),
    })
  })

  it('renders the Cards and Calendar views with a link to the generic source', async () => {
    listOrganizationLists.mockResolvedValue([
      { id: 'list-1', name: 'Tasks', domain: 'tasks', description: '', visibility: 'private' },
    ])
    listOrganizationItems.mockResolvedValue([
      {
        id: 'item-1',
        listId: 'list-1',
        title: 'Armchair',
        sourceRef: { domain: 'item', id: 'source-1' },
        source: { available: true, title: 'Armchair', date: '2026-01-01T00:00:00Z' },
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
      persisted('cards', 'Cards', 'cards'),
      persisted('calendar', 'Due dates', 'calendar'),
    ])
    const wrapper = mount(ListsView, {
      global: {
        stubs: { RouterLink: { props: ['to'], template: '<a :href="to.path"><slot /></a>' } },
      },
    })
    await flushPromises()
    for (const name of ['Cards', 'Due dates']) {
      await wrapper
        .findAll('[role="tab"]')
        .find((tab) => tab.text() === name)!
        .trigger('click')
      expect(wrapper.find('section[aria-live="polite"] a[href="/lists"]').exists()).toBe(true)
    }
  })

  it('disables the generic link when its source is archived', async () => {
    listOrganizationLists.mockResolvedValue([
      { id: 'list-1', name: 'Tasks', domain: 'tasks', description: '', visibility: 'private' },
    ])
    listOrganizationItems.mockResolvedValue([
      {
        id: 'item-1',
        listId: 'list-1',
        title: 'Armchair',
        sourceRef: { domain: 'item', id: 'source-1' },
        source: { available: true, archived: true },
      },
    ])
    const wrapper = mount(ListsView)
    await flushPromises()
    expect(wrapper.text()).toContain('Source archived')
    expect(wrapper.find('a[href="/lists?item=source-1"]').exists()).toBe(false)
  })

  it('filters the items then saves a new table view attached to the list', async () => {
    listOrganizationLists.mockResolvedValue([
      {
        id: 'list-1',
        name: 'Purchases',
        domain: 'purchases',
        description: '',
        visibility: 'private',
      },
    ])
    listOrganizationItems.mockResolvedValue([
      { id: 'item-1', listId: 'list-1', title: 'Sofa', status: 'to buy', order: 1 },
      { id: 'item-2', listId: 'list-1', title: 'Lamp', status: 'completed', order: 2 },
    ])
    createSavedView.mockResolvedValue({
      id: 'view-new',
      name: 'Sofas',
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
      .find((tab) => tab.text() === 'Table')!
      .trigger('click')
    await wrapper.get('input[placeholder="Search"]').setValue('Sofa')
    expect(wrapper.findAll('tbody tr')).toHaveLength(1)
    expect(wrapper.text()).not.toContain('View changed')

    await wrapper
      .findAll('button')
      .find((button) => button.text().startsWith('Filter'))!
      .trigger('click')
    await flushPromises()
    await body()
      .findAll('button')
      .find((button) => button.text().includes('Add a filter'))!
      .trigger('click')
    await body().get('input[aria-label="Value of filter 1"]').setValue('Sofa')
    expect(wrapper.text()).toContain('View changed')
    expect(wrapper.findAll('tbody tr')).toHaveLength(1)

    await wrapper
      .findAll('button')
      .find((button) => button.text().includes('Save as a new view'))!
      .trigger('click')
    const dialog = document.body.querySelector('[role="dialog"][aria-label="Save as a new view"]')!
    const nameField = dialog.querySelector<HTMLInputElement>('input')!
    expect(nameField.value).toBe('Table')
    nameField.value = 'Sofas'
    nameField.dispatchEvent(new Event('input'))
    await wrapper.vm.$nextTick()
    dialog.querySelector('form')!.dispatchEvent(new Event('submit', { cancelable: true }))
    await flushPromises()
    expect(createSavedView).toHaveBeenCalledWith(
      expect.objectContaining({
        name: 'Sofas',
        domain: 'follow_up_list',
        density: 'confortable',
        location: { level: 'list', id: 'list-1' },
        configuration: expect.objectContaining({
          kind: 'table',
          listIds: ['list-1'],
          density: 'comfortable',
          filters: [{ field: 'title', operator: 'contains', values: ['Sofa'] }],
        }),
      }),
    )
    expect(wrapper.get('[role="tab"][aria-selected="true"]').text()).toBe('Sofas')
    expect(wrapper.text()).not.toContain('Unsaved changes')
  })

  it('quickly adds an item to the selected list and opens its detail', async () => {
    listOrganizationLists.mockResolvedValue([
      {
        id: 'list-1',
        name: 'To do',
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
      title: 'Fix the door',
    })
    const wrapper = mount(ListsView)
    await flushPromises()
    await wrapper.get('#quick-add-title').setValue('Fix the door')
    await wrapper.get('form[aria-label="Add an item"]').trigger('submit')
    await flushPromises()
    expect(createOrganizationItem).toHaveBeenCalledWith(
      'list-1',
      'task',
      'Fix the door',
      undefined,
      undefined,
    )
    expect(wrapper.text()).toContain('Item added.')
    expect(wrapper.text()).toContain('Item details')
    expect(wrapper.text()).toContain('Fix the door')
  })

  it('presents error and empty states', async () => {
    listOrganizationLists.mockRejectedValue(new Error('offline'))
    const wrapper = mount(ListsView)
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('Could not load')

    listOrganizationLists.mockResolvedValue([])
    const empty = mount(ListsView)
    await flushPromises()
    expect(empty.text()).toContain('No lists yet')
  })

  it('does not crash on a list with an incomplete generic relation', async () => {
    listOrganizationLists.mockResolvedValue([
      { id: 'list-1', name: 'Tasks', domain: 'tasks', visibility: 'shared' },
    ])
    listOrganizationItems.mockResolvedValue([
      { id: 'item-1', listId: 'list-1', sourceRef: { domain: 'item', id: 'missing' } },
    ])
    const wrapper = mount(ListsView)
    await flushPromises()

    expect(wrapper.text()).toContain('Tasks')
    expect(wrapper.text()).toContain('Source unavailable')
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('presents an explicit state when the loading of the items fails', async () => {
    listOrganizationLists.mockResolvedValue([
      { id: 'budgets', name: 'Budgets', domain: 'budgets', visibility: 'shared' },
    ])
    listOrganizationItems.mockRejectedValue(new Error('offline'))
    const wrapper = mount(ListsView)
    await flushPromises()

    expect(wrapper.get('[role="alert"]').text()).toContain('Could not load the items')
    expect(wrapper.text()).not.toContain('Loading…')
  })

  it('only loads the active list and keeps it usable when another one fails', async () => {
    listOrganizationLists.mockResolvedValue([
      { id: 'list-1', name: 'First', domain: 'tasks', visibility: 'private' },
      { id: 'list-2', name: 'Seconde', domain: 'tasks', visibility: 'private' },
    ])
    listOrganizationItems.mockImplementation((listId: string) =>
      listId === 'list-1'
        ? Promise.resolve([{ id: 'item-1', listId, title: 'Item visible', status: 'To do' }])
        : Promise.reject(new Error('offline')),
    )
    const wrapper = mount(ListsView)
    await flushPromises()

    expect(listOrganizationItems).toHaveBeenCalledTimes(1)
    expect(listOrganizationItems).toHaveBeenCalledWith('list-1', false, { summary: true })
    expect(wrapper.text()).toContain('Item visible')
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('retries the active list without closing the draft or losing its place', async () => {
    const item = {
      id: 'item-1',
      listId: 'list-1',
      type: 'task',
      title: 'Initial title',
      status: 'To do',
      order: 1,
      version: 1,
    }
    routeQuery.query = reactive({ listId: 'list-1' })
    listOrganizationLists.mockResolvedValue([
      { id: 'list-1', name: 'First', domain: 'tasks', visibility: 'private' },
    ])
    listOrganizationItems
      .mockResolvedValueOnce([item])
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce([item])

    const wrapper = mount(ListsView)
    await flushPromises()
    routeQuery.query.item = item.id
    await flushPromises()
    await body().get('#item-title').setValue('Unsaved draft')

    const listScreen = wrapper.findComponent({ name: 'ListScreen' })
    await listScreen.props('reload')(true)
    await flushPromises()

    expect(wrapper.get('[role="alert"]').text()).toContain('Could not load the items of this list.')
    expect(routeQuery.query.listId).toBe('list-1')
    expect((body().get('#item-title').element as HTMLInputElement).value).toBe('Unsaved draft')

    const retry = wrapper.findAll('button').find((button) => button.text().includes('Try again'))
    expect(retry).toBeDefined()
    await retry!.trigger('click')
    await flushPromises()

    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    expect(routeQuery.query.listId).toBe('list-1')
    expect((body().get('#item-title').element as HTMLInputElement).value).toBe('Unsaved draft')
  })

  it('ignores the answer for the items of a list left during a quick navigation', async () => {
    listOrganizationLists.mockResolvedValue([
      { id: 'list-1', name: 'First', domain: 'tasks', visibility: 'private' },
      { id: 'list-2', name: 'Seconde', domain: 'tasks', visibility: 'private' },
    ])
    let resolveSecond!: (items: unknown[]) => void
    listOrganizationItems.mockImplementation((listId: string) => {
      if (listId === 'list-2')
        return new Promise((resolve) => {
          resolveSecond = resolve
        })
      return Promise.resolve([{ id: 'item-1', listId, title: 'Item initial', status: 'To do' }])
    })
    const wrapper = mount(ListsView)
    await flushPromises()
    routeQuery.query.listId = 'list-2'
    await wrapper.vm.$nextTick()
    routeQuery.query.listId = 'list-1'
    resolveSecond([{ id: 'item-2', listId: 'list-2', title: 'Outdated answer' }])
    await flushPromises()

    expect(listOrganizationItems).toHaveBeenCalledTimes(3)
    expect(wrapper.text()).toContain('Item initial')
    expect(wrapper.text()).not.toContain('Outdated answer')
  })

  it('configures a typed command and its shortcut', async () => {
    const list = {
      id: 'list-1',
      name: 'Purchases',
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
      .find((button) => button.text().includes('Add a command'))!
      .trigger('click')
    await body().get('form[aria-label="Configure a command"] input').setValue('Create task')
    await chooseField(wrapper, 'Allowed action', 'create-item')
    await body().get('input[placeholder="e.g. task"]').setValue('task')
    await body().get('input[placeholder="Alt+N"]').setValue('Alt+N')
    await body().get('form[aria-label="Configure a command"]').trigger('submit')
    await flushPromises()
    expect(updateOrganizationList).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'list-1', version: 4 }),
      [
        expect.objectContaining({
          label: 'Create task',
          kind: 'create-item',
          itemType: 'task',
          shortcut: 'alt+n',
        }),
      ],
    )
    expect(body().text()).toContain('Create task')
  })

  it('blocks a shortcut collision between lists', async () => {
    listOrganizationLists.mockResolvedValue([
      {
        id: 'list-1',
        name: 'Purchases',
        domain: 'purchases',
        description: '',
        visibility: 'private',
        commands: [{ id: 'existing', label: 'Open', kind: 'open-list', shortcut: 'ctrl+k' }],
        version: 1,
      },
    ])
    listOrganizationItems.mockResolvedValue([])
    const wrapper = mount(ListsView, { attachTo: document.body })
    await flushPromises()
    await openSettings(wrapper)
    await body()
      .findAll('button')
      .find((button) => button.text().includes('Add a command'))!
      .trigger('click')
    await body().get('form[aria-label="Configure a command"] input').setValue('Other command')
    await body().get('input[placeholder="Alt+N"]').setValue('Ctrl+K')
    expect(body().text()).toContain('This shortcut is reserved')
    expect(body().get('form button[type="submit"]').attributes('disabled')).toBeDefined()
    expect(updateOrganizationList).not.toHaveBeenCalled()
  })

  it('reloads the version of the list after an optimistic conflict', async () => {
    const original = {
      id: 'list-1',
      name: 'Purchases',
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
      commands: [{ id: 'other', label: 'Concurrent command', kind: 'open-list' }],
    }
    listOrganizationLists.mockResolvedValueOnce([original]).mockResolvedValueOnce([latest])
    listOrganizationItems.mockResolvedValue([])
    updateOrganizationList.mockRejectedValue(new ApiError('stale', 409))
    const wrapper = mount(ListsView, { attachTo: document.body })
    await flushPromises()
    await openSettings(wrapper)
    await body()
      .findAll('button')
      .find((button) => button.text().includes('Add a command'))!
      .trigger('click')
    await body().get('form[aria-label="Configure a command"] input').setValue('My command')
    await body().get('form[aria-label="Configure a command"]').trigger('submit')
    await flushPromises()
    expect(body().get('[role="alert"]').text()).toContain('changed elsewhere')
    expect(body().text()).toContain('Concurrent command')
    expect(updateOrganizationList).toHaveBeenCalledWith(
      expect.objectContaining({ version: 1 }),
      expect.any(Array),
    )
  })

  const placedList = {
    id: 'list-1',
    name: 'Purchases',
    domain: 'purchases',
    description: 'Follow-up',
    visibility: 'private',
    icon: '',
    color: '',
    spaceId: 'home',
    folderId: 'purchases',
    version: 1,
  }
  const placeInHierarchy = () => {
    const workspace = useWorkspace()
    workspace.spaces.value = [
      {
        id: 'home',
        ownerId: 'o',
        name: 'Home',
        description: '',
        icon: '',
        color: '',
        order: 1,
        version: 1,
      },
    ]
    workspace.folders.value = [
      {
        id: 'purchases',
        ownerId: 'o',
        spaceId: 'home',
        name: 'Purchases and quotes',
        icon: '',
        color: '',
        order: 1,
        version: 1,
      },
    ]
    workspace.lists.value = [placedList as never]
  }

  it('changes the name, description, icon and color of the list', async () => {
    listOrganizationLists.mockResolvedValue([placedList])
    listOrganizationItems.mockResolvedValue([])
    placeInHierarchy()
    saveOrganizationList.mockResolvedValue({ ...placedList, name: 'My purchases', version: 2 })
    const wrapper = mount(ListsView, { attachTo: document.body })
    await flushPromises()
    await wrapper
      .findAll('button')
      .find((button) => button.text().includes('Edit the list'))!
      .trigger('click')
    const name = document.body.querySelector<HTMLInputElement>('input[maxlength="80"]')!
    expect(name.value).toBe('Purchases')
    name.value = 'My purchases'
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
      name: 'My purchases',
      description: 'Follow-up',
      icon: '',
      color: 'green',
      slug: '',
    })
    expect(document.body.querySelector('[role="dialog"]')).toBeNull()
    wrapper.unmount()
  })

  it('reloads the lists without a loading screen when the tree changes', async () => {
    listOrganizationLists.mockResolvedValue([placedList])
    listOrganizationItems.mockResolvedValue([])
    const wrapper = mount(ListsView)
    await flushPromises()
    listOrganizationLists.mockResolvedValue([{ ...placedList, name: 'Renamed purchases' }])
    window.dispatchEvent(new Event('girdra:workspace-changed'))
    await wrapper.vm.$nextTick()
    expect(wrapper.text()).not.toContain('Loading…')
    await flushPromises()
    expect(wrapper.text()).toContain('Renamed purchases')
    expect(listOrganizationItems).toHaveBeenCalledTimes(1)
    wrapper.unmount()
  })

  it('no longer shows chips or a grid that repeat the navigation tree', async () => {
    listOrganizationLists.mockResolvedValue([
      placedList,
      { ...placedList, id: 'list-2', name: 'Quotes' },
    ])
    listOrganizationItems.mockResolvedValue([])
    const wrapper = mount(ListsView)
    await flushPromises()
    expect(wrapper.find('nav[aria-label="Available lists"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('Open the space')
    expect(wrapper.findAll('h3')).toHaveLength(0)
  })

  it('puts the administration of the commands in a settings dialog', async () => {
    listOrganizationLists.mockResolvedValue([placedList])
    listOrganizationItems.mockResolvedValue([])
    const wrapper = mount(ListsView, { attachTo: document.body })
    await flushPromises()
    expect(wrapper.text()).not.toContain('Commands and shortcuts')
    await openSettings(wrapper)
    const dialog = document.body.querySelector('[role="dialog"][aria-label="List settings"]')!
    expect(dialog.textContent).toContain('Commands and shortcuts')
    expect(dialog.textContent).toContain('Purchases')
    wrapper.unmount()
  })

  it('offers the existing types of the list for the quick creation and selects the most common one', async () => {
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
