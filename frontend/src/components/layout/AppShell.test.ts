import { flushPromises, mount } from '@vue/test-utils'
import { fieldBy, fieldOptions } from '@/test/selectField'
import { reactive, ref } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { resetTaskTypesForTests } from '@/composables/useTaskTypes'
import { useProductivityPreferences } from '@/composables/useProductivityPreferences'
import { resetHouseholdMembersForTests } from '@/composables/useHouseholdMembers'
import AppShell from './AppShell.vue'

const mocks = vi.hoisted(() => ({
  push: vi.fn(),
  notifications: vi.fn(),
  health: vi.fn(),
  createOrganizationItem: vi.fn(),
  householdMembers: vi.fn(),
  accessGrants: vi.fn(),
  listTaskTypes: vi.fn(),
  syncOfflineOperations: vi.fn(),
  route: {
    name: 'lists' as string | undefined,
    path: '/lists',
    params: {} as Record<string, string>,
    query: {} as Record<string, string>,
  },
  user: { value: { name: 'Ada Lovelace', email: 'ada@girdra.test' } },
}))

const route = reactive(mocks.route)
vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => ({
    push: mocks.push,
    resolve: (to: string | { path: string }) => ({
      fullPath: typeof to === 'string' ? to : to.path,
    }),
  }),
}))
vi.mock('@/composables/useAuth', () => ({
  useAuth: () => ({ user: ref(mocks.user.value), logout: vi.fn(), isAdmin: ref(true) }),
}))
vi.mock('@/lib/api', () => ({
  ApiError: class ApiError extends Error {},
  createOrganizationItem: mocks.createOrganizationItem,
  syncOfflineOperations: mocks.syncOfflineOperations,
  listSavedViews: vi.fn().mockResolvedValue([]),
  createSavedView: vi.fn(),
  archiveSavedView: vi.fn(),
  api: {
    notifications: mocks.notifications,
    appPreferences: vi.fn().mockResolvedValue({ version: 1, pinned: [] }),
    health: mocks.health,
    householdMembers: mocks.householdMembers,
    accessGrants: mocks.accessGrants,
    listTaskTypes: mocks.listTaskTypes,
    listOrganizationSpaces: vi.fn().mockResolvedValue([]),
    listOrganizationFolders: vi.fn().mockResolvedValue([]),
    listOrganizationLists: vi.fn().mockResolvedValue([
      {
        id: 'l1',
        name: 'Home',
        description: '',
        domain: 'tasks',
        visibility: 'shared',
        sharedWith: ['Alan Turing'],
        version: 1,
      },
      { id: 'l2', name: 'Projects', description: '', domain: 'tasks', version: 1 },
    ]),
  },
}))
vi.mock('vue-sonner', () => ({
  toast: Object.assign(vi.fn(), {
    success: vi.fn(),
    error: vi.fn(),
    info: vi.fn(),
    loading: vi.fn(),
  }),
  Toaster: { render: () => null },
}))

const RouterLink = {
  props: ['to'],
  template: '<a :href="typeof to === \'string\' ? to : to.path"><slot /></a>',
}
const mountShell = () =>
  mount(AppShell, {
    attachTo: document.body,
    slots: { default: '<p>Content</p>' },
    global: {
      stubs: { RouterLink, WorkspaceTree: { template: '<div role="tree">tree</div>' } },
    },
  })

const settle = async () => {
  await flushPromises()
  await new Promise((resolve) => setTimeout(resolve, 20))
}

beforeEach(() => {
  localStorage.clear()
  resetHouseholdMembersForTests()
  resetTaskTypesForTests()
  mocks.push.mockReset()
  mocks.createOrganizationItem.mockReset().mockResolvedValue({ id: 'new-1' })
  mocks.householdMembers.mockReset().mockResolvedValue([])
  mocks.accessGrants.mockReset().mockResolvedValue([])
  mocks.listTaskTypes.mockReset().mockResolvedValue([])
  mocks.syncOfflineOperations.mockReset().mockResolvedValue(undefined)
  mocks.notifications.mockReset().mockResolvedValue([
    { id: 'n1', title: 'A', readAt: undefined },
    { id: 'n2', title: 'B', readAt: '2026-10-01T00:00:00Z' },
    { id: 'n3', title: 'C' },
  ])
  mocks.health
    .mockReset()
    .mockResolvedValue({ status: 'ok', service: 'girdra-api', version: '1a2b3c4' })
  mocks.route.path = '/lists'
  mocks.route.query = { listId: 'l1' }
})
afterEach(() => {
  document.body.innerHTML = ''
})

describe('AppShell', () => {
  it('exposes the main navigation without duplicates', async () => {
    const wrapper = mountShell()
    await settle()
    const nav = wrapper.get('aside nav[aria-label="Main navigation"]')
    const hrefs = nav.findAll('a').map((link) => link.attributes('href'))
    expect(hrefs).toEqual(['/', '/notifications', '/dashboards', '/archive'])
    expect(new Set(hrefs).size).toBe(hrefs.length)
    expect(wrapper.get('aside').find('[role="tree"]').exists()).toBe(true)
    wrapper.unmount()
  })

  it('shows the number of unread notifications', async () => {
    const wrapper = mountShell()
    await settle()
    const inbox = wrapper.get('aside a[href="/notifications"]')
    expect(inbox.text()).toContain('Inbox')
    expect(inbox.text()).toContain('2')
    wrapper.unmount()
  })

  it('remembers the folded state of the sidebar', async () => {
    const wrapper = mountShell()
    await settle()
    await wrapper.get('aside button[aria-label="Collapse the sidebar"]').trigger('click')
    expect(
      JSON.parse(localStorage.getItem('girdra-productivity-preferences')!).sidebarCollapsed,
    ).toBe(true)
    expect(wrapper.get('aside').attributes('style')).toContain('--size-sidebar-collapsed')
    expect(wrapper.find('aside [role="tree"]').exists()).toBe(false)
    wrapper.unmount()

    const again = mountShell()
    await settle()
    expect(again.get('aside').attributes('style')).toContain('--size-sidebar-collapsed')
    again.unmount()
  })

  it('shows the breadcrumb, the members and the sharing of the current list', async () => {
    mocks.householdMembers.mockResolvedValue([
      {
        id: 'owner',
        email: 'ada@girdra.test',
        name: 'Ada Lovelace',
        role: 'owner',
        status: 'active',
      },
      {
        id: 'alan',
        email: 'alan@girdra.test',
        name: 'Alan Turing',
        role: 'member',
        status: 'active',
      },
      {
        id: 'grace',
        email: 'grace@girdra.test',
        name: 'Grace Hopper',
        role: 'member',
        status: 'active',
      },
    ])
    mocks.accessGrants.mockResolvedValue([
      {
        id: 'grant-1',
        memberId: 'alan',
        level: 'list',
        resourceId: 'l1',
        permission: 'read',
        inherited: false,
        version: 1,
        createdAt: '',
        updatedAt: '',
      },
    ])
    const wrapper = mountShell()
    await settle()
    expect(wrapper.get('h1').text()).toBe('Home')
    expect(wrapper.get('nav[aria-label="Breadcrumb"]').text()).toContain('Home')
    const avatars = wrapper.get('[role="img"][aria-label]').attributes('aria-label')
    expect(avatars).toContain('Ada Lovelace')
    expect(avatars).toContain('Alan Turing')
    expect(avatars).not.toContain('Grace Hopper')
    expect(wrapper.find('button[aria-label="Share"]').exists()).toBe(true)
    expect(mocks.accessGrants).toHaveBeenCalledWith({ level: 'list', resourceId: 'l1' })
    wrapper.unmount()
  })

  it('adds the current list to the favorites and removes it from the top bar', async () => {
    const wrapper = mountShell()
    await settle()
    const star = () => wrapper.get('header button[aria-pressed]')
    expect(star().attributes('aria-pressed')).toBe('false')
    await star().trigger('click')
    expect(star().attributes('aria-pressed')).toBe('true')
    expect(star().attributes('aria-label')).toBe('Remove the list from favorites')
    wrapper.unmount()
  })

  it('creates an item from “New item” in the current list', async () => {
    const wrapper = mountShell()
    await settle()
    await wrapper
      .findAll('header button')
      .find((button) => button.text().includes('New item'))!
      .trigger('click')
    await settle()
    const dialog = document.body.querySelector('[role="dialog"]')!
    const select = fieldBy(wrapper, 'List')
    expect(select.props('modelValue')).toBe('l1')
    expect(fieldOptions(wrapper, 'List').map((option) => option.value)).toEqual(['l1', 'l2'])
    const title = dialog.querySelector('input[maxlength="200"]') as HTMLInputElement
    title.value = 'Call the plumber'
    title.dispatchEvent(new Event('input', { bubbles: true }))
    ;(dialog.querySelector('form') as HTMLFormElement).dispatchEvent(
      new Event('submit', { bubbles: true, cancelable: true }),
    )
    await settle()
    expect(mocks.createOrganizationItem).toHaveBeenCalledWith('l1', 'task', 'Call the plumber')
    expect(mocks.push).toHaveBeenCalledWith({
      path: '/lists',
      query: { listId: 'l1', item: 'new-1' },
    })
    wrapper.unmount()
  })

  it('uses the configured default type for a new task', async () => {
    mocks.listTaskTypes.mockResolvedValue([
      {
        id: 'bug',
        workspaceId: 'space-1',
        name: 'Bug',
        singularName: 'Bug',
        pluralName: 'Bugs',
        icon: 'bug',
        color: 'red',
        description: '',
        order: 2,
        statuses: [],
        fields: [],
        defaultForLists: true,
        active: true,
        version: 1,
      },
    ])
    const wrapper = mountShell()
    await settle()
    await wrapper
      .findAll('header button')
      .find((button) => button.text().includes('New item'))!
      .trigger('click')
    await settle()
    expect(fieldBy(wrapper, 'Type').props('modelValue')).toBe('Bug')
    wrapper.unmount()
  })

  it('opens the creation with the N key, except while typing', async () => {
    const wrapper = mountShell()
    await settle()
    const input = document.createElement('input')
    document.body.appendChild(input)
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'n', bubbles: true }))
    await settle()
    expect(document.body.querySelector('[role="dialog"]')).toBeNull()
    document.body.dispatchEvent(new KeyboardEvent('keydown', { key: 'n', bubbles: true }))
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'n' }))
    await settle()
    expect(document.body.querySelector('[role="dialog"]')?.textContent).toContain('New item')
    wrapper.unmount()
  })

  it('opens the mobile menu in a named drawer that closes with Escape', async () => {
    const wrapper = mountShell()
    await settle()
    await wrapper.get('header button[aria-label="Open the menu"]').trigger('click')
    await settle()
    const drawer = document.body.querySelector('[role="dialog"]')!
    expect(drawer.textContent).toContain('Main menu')
    expect(drawer.querySelector('nav[aria-label="Main navigation"]')).not.toBeNull()
    drawer.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await settle()
    expect(document.body.querySelector('[role="dialog"]')).toBeNull()
    wrapper.unmount()
  })

  it('opens the profile drawer with the versions of the web app and the API', async () => {
    const wrapper = mountShell()
    await settle()
    expect(document.body.querySelector('[data-testid="profile-drawer"]')).toBeNull()
    await wrapper.get('aside [data-testid="open-profile"]').trigger('click')
    await settle()
    const drawer = document.body.querySelector('[data-testid="profile-drawer"]')!
    expect(drawer.getAttribute('role')).toBe('dialog')
    expect(drawer.textContent).toContain('Ada Lovelace')
    expect(drawer.querySelector('[data-testid="front-version"]')!.textContent!.trim()).toBe('dev')
    expect(drawer.querySelector('[data-testid="api-version"]')!.textContent!.trim()).toBe('1a2b3c4')
    expect(mocks.health).toHaveBeenCalled()
    wrapper.unmount()
  })

  it('opens the same drawer from the version of the top bar', async () => {
    const wrapper = mountShell()
    await settle()
    expect(wrapper.get('[data-testid="topbar-version"]').text()).toBe('dev')
    await wrapper.get('[data-testid="topbar-version"]').trigger('click')
    await settle()
    expect(document.body.querySelector('[data-testid="profile-drawer"]')).not.toBeNull()
    wrapper.unmount()
  })

  it('follows the sequence G then I to the Inbox, but not while typing', async () => {
    const wrapper = mountShell()
    await settle()
    const press = (key: string, target: EventTarget = window) =>
      target.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
    press('g')
    press('i')
    expect(mocks.push).toHaveBeenCalledWith('/notifications')
    mocks.push.mockClear()
    const input = document.createElement('input')
    document.body.appendChild(input)
    press('g', input)
    press('i', input)
    expect(mocks.push).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('opens the help with “?” and lists the shortcuts of the registry', async () => {
    const wrapper = mountShell()
    await settle()
    window.dispatchEvent(new KeyboardEvent('keydown', { key: '?', shiftKey: true }))
    await settle()
    const dialog = document.body.querySelector('[role="dialog"]')!
    expect(dialog.textContent).toContain('Keyboard shortcuts')
    for (const label of ['Open the command palette', 'Rename', 'Go to the inbox', 'Archive'])
      expect(dialog.textContent, label).toContain(label)
    wrapper.unmount()
  })

  it('keeps ⌘⇧N active in a field, but not the N key alone', async () => {
    const wrapper = mountShell()
    await settle()
    const input = document.createElement('input')
    document.body.appendChild(input)
    input.dispatchEvent(new KeyboardEvent('keydown', { key: 'n', bubbles: true }))
    await settle()
    expect(document.body.querySelector('[role="dialog"]')).toBeNull()
    input.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'N', ctrlKey: true, shiftKey: true, bubbles: true }),
    )
    await settle()
    expect(document.body.querySelector('[role="dialog"]')?.textContent).toContain('New item')
    wrapper.unmount()
  })

  it('ignores the shortcuts once they are disabled in the preferences', async () => {
    const { preferences } = useProductivityPreferences()
    preferences.value.shortcutsEnabled = false
    const wrapper = mountShell()
    await settle()
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'n' }))
    await settle()
    expect(document.body.querySelector('[role="dialog"]')).toBeNull()
    preferences.value.shortcutsEnabled = true
    wrapper.unmount()
  })
})
