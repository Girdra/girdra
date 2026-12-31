import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import HomeView from './HomeView.vue'

const apiMocks = vi.hoisted(() => ({
  ApiError: class ApiError extends Error {
    status: number
    constructor(message: string, status: number) {
      super(message)
      this.status = status
    }
  },
  appPreferences: vi.fn(),
  updateAppPreferences: vi.fn(),
  session: vi.fn(),
  listOrganizationSpaces: vi.fn(),
  listOrganizationLists: vi.fn(),
  listOrganizationItems: vi.fn(),
  getOrganizationItem: vi.fn(),
  notifications: vi.fn(),
  githubPullRequests: vi.fn(),
  completeOrganizationItem: vi.fn(),
  saveOrganizationItem: vi.fn(),
}))

vi.mock('@/lib/api', () => ({ api: apiMocks, ApiError: apiMocks.ApiError }))

describe('HomeView', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    apiMocks.appPreferences.mockResolvedValue({
      version: 1,
      pinned: [],
      home: { widgets: ['deadlines', 'to-process'] },
    })
    apiMocks.listOrganizationLists.mockResolvedValue([
      { id: 'tasks', name: 'Tasks', capability: 'managed', spaceId: 'work' },
      { id: 'projects', name: 'Projects', capability: 'managed', spaceId: 'home' },
      { id: 'projection', name: 'Projects', capability: 'projected', spaceId: 'work' },
    ])
    apiMocks.session.mockResolvedValue({
      authenticated: true,
      email: 'me@example.test',
      name: 'Me',
    })
    apiMocks.listOrganizationSpaces.mockResolvedValue([{ id: 'home' }, { id: 'work' }])
    apiMocks.listOrganizationItems.mockImplementation(async (listId: string) =>
      listId === 'tasks'
        ? [
            {
              id: 'overdue',
              listId,
              title: 'Late task',
              dueAt: '2020-01-01T00:00:00Z',
              status: 'In progress',
              version: 1,
            },
            {
              id: 'mine',
              listId,
              title: 'My own task',
              dueAt: '2020-01-03T00:00:00Z',
              owner: 'me',
              status: 'In progress',
              version: 1,
            },
            {
              id: 'unassigned',
              listId,
              title: 'Not assigned',
              dueAt: '2020-01-04T00:00:00Z',
              owner: '',
              status: 'In progress',
              version: 1,
            },
            {
              id: 'other',
              listId,
              title: 'Assigned to someone else',
              dueAt: '2020-01-05T00:00:00Z',
              owner: 'other@example.test',
              status: 'In progress',
              version: 1,
            },
          ]
        : listId === 'projection'
          ? [
              {
                id: 'projected-item',
                listId,
                title: 'Projected due date',
                dueAt: '2020-01-06T00:00:00Z',
                status: 'In progress',
                sourceRef: { domain: 'item', id: 'source-task' },
                source: {
                  available: true,
                  itemId: 'source-task',
                  listId: 'projects',
                  statusGroup: 'active',
                  date: '2020-01-06T00:00:00Z',
                  version: 4,
                },
                version: 1,
              },
            ]
          : [
              {
                id: 'open',
                listId,
                title: 'PR to review',
                dueAt: '2020-01-02T00:00:00Z',
                status: 'In progress',
                version: 1,
              },
            ],
    )
    apiMocks.notifications.mockResolvedValue([{ id: 'n1' }, { id: 'n2', readAt: '2020-01-01' }])
    apiMocks.githubPullRequests.mockImplementation(async (spaceId: string) => [
      { id: spaceId, draft: false, reviewState: 'pending' },
    ])
    apiMocks.updateAppPreferences.mockImplementation(async (body) => ({
      version: body.version + 1,
      pinned: [],
      home: body.home,
    }))
    apiMocks.saveOrganizationItem.mockResolvedValue({})
    apiMocks.getOrganizationItem.mockResolvedValue({
      id: 'source-task',
      listId: 'projects',
      title: 'Projected due date',
      status: 'In progress',
      dueAt: '2020-01-06T00:00:00Z',
      version: 4,
    })
    apiMocks.completeOrganizationItem.mockResolvedValue({})
  })

  it('gathers the multi-list due dates and the blocks to handle from the read models', async () => {
    const wrapper = mount(HomeView, {
      global: {
        stubs: {
          RouterLink: {
            props: { to: { type: [String, Object], required: true } },
            template: '<a :href="typeof to === \'string\' ? to : to.path"><slot /></a>',
          },
        },
      },
    })
    await flushPromises()

    expect(wrapper.text()).toContain('Late task')
    expect(wrapper.text()).toContain('PR to review')
    expect(wrapper.text()).toContain('My own task')
    expect(wrapper.text()).toContain('Not assigned')
    expect(wrapper.text()).toContain('Projected due date')
    expect(wrapper.text()).toContain('Tasks ·')
    expect(wrapper.text()).toContain('Projects ·')
    expect(wrapper.text()).not.toContain('Assigned to someone else')
    expect(wrapper.text()).not.toContain('Payments to check')
    expect(wrapper.text()).toContain('Unread notifications')
    expect(wrapper.text()).toContain('Pending pull requests')
    expect(apiMocks.listOrganizationItems).toHaveBeenCalledWith('tasks', false, { summary: true })
    expect(apiMocks.listOrganizationItems).toHaveBeenCalledWith('projection', false, {
      summary: true,
    })
    expect(wrapper.find('a[href="/lists?listId=tasks&item=overdue"]').exists()).toBe(true)
    expect(apiMocks.githubPullRequests).toHaveBeenCalledTimes(2)
    expect(wrapper.get('[aria-label="To process"]').text()).toContain('2')
  })

  it('completes the canonical source of a projected due date', async () => {
    const wrapper = mount(HomeView, {
      global: {
        stubs: {
          RouterLink: {
            props: { to: { type: [String, Object], required: true } },
            template: '<a :href="typeof to === \'string\' ? to : to.path"><slot /></a>',
          },
        },
      },
    })
    await flushPromises()

    await wrapper.get('button[aria-label="Complete Projected due date"]').trigger('click')
    await flushPromises()

    expect(apiMocks.getOrganizationItem).toHaveBeenCalledWith('source-task')
    expect(apiMocks.completeOrganizationItem).toHaveBeenCalledWith(
      'source-task',
      expect.objectContaining({ version: 4 }),
    )
  })

  it('postpones the canonical source of a projected due date', async () => {
    const wrapper = mount(HomeView, {
      global: {
        stubs: {
          RouterLink: {
            props: { to: { type: [String, Object], required: true } },
            template: '<a :href="typeof to === \'string\' ? to : to.path"><slot /></a>',
          },
        },
      },
    })
    await flushPromises()

    await wrapper
      .get('button[aria-label="Postpone Projected due date by one day"]')
      .trigger('click')
    await flushPromises()

    expect(apiMocks.getOrganizationItem).toHaveBeenCalledWith('source-task')
    expect(apiMocks.saveOrganizationItem).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'source-task', listId: 'projects' }),
      { dueAt: '2020-01-07T00:00:00.000Z' },
    )
  })

  it('saves the selection and the order of the widgets on the server', async () => {
    const wrapper = mount(HomeView, {
      global: {
        stubs: {
          RouterLink: { template: '<a><slot /></a>' },
        },
      },
    })
    await flushPromises()
    await wrapper.get('button[aria-expanded]').trigger('click')
    await wrapper.get('button[aria-label="Move Due dates down"]').trigger('click')
    await flushPromises()

    expect(apiMocks.updateAppPreferences).toHaveBeenCalledWith({
      version: 1,
      home: { widgets: ['to-process', 'deadlines'] },
    })
    expect(
      wrapper
        .findAll('section[aria-label="Due dates"], section[aria-label="To process"]')
        .map((section) => section.attributes('aria-label')),
    ).toEqual(['To process', 'Due dates'])
  })

  it('reloads the version and the widgets of the server after a preference conflict', async () => {
    apiMocks.updateAppPreferences.mockRejectedValueOnce(new apiMocks.ApiError('Conflict', 409))
    apiMocks.appPreferences
      .mockResolvedValueOnce({
        version: 1,
        pinned: [],
        home: { widgets: ['deadlines', 'to-process'] },
      })
      .mockResolvedValueOnce({
        version: 4,
        pinned: [],
        home: { widgets: ['to-process'] },
      })
    const wrapper = mount(HomeView, {
      global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } },
    })
    await flushPromises()
    await wrapper.get('button[aria-expanded]').trigger('click')
    await wrapper.get('button[aria-label="Move Due dates down"]').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('Your preferences changed in another session')
    expect((wrapper.get('input[type="checkbox"]').element as HTMLInputElement).checked).toBe(false)
    await wrapper.get('input[type="checkbox"]').trigger('change')
    await flushPromises()
    expect(apiMocks.updateAppPreferences).toHaveBeenLastCalledWith({
      version: 4,
      home: { widgets: ['to-process', 'deadlines'] },
    })
  })

  it('shows the Pull Requests as unavailable when the read fails in a space', async () => {
    apiMocks.githubPullRequests.mockImplementation(async (spaceId: string) => {
      if (spaceId === 'work') throw new Error('GitHub unavailable')
      return [{ id: 'home-pr', draft: false, reviewState: 'pending' }]
    })
    const wrapper = mount(HomeView, {
      global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } },
    })
    await flushPromises()

    expect(wrapper.text()).toContain('Unavailable')
    expect(wrapper.text()).toContain('Could not load the pull requests of all the spaces')
    expect(wrapper.get('[aria-label="To process"]').text()).not.toContain('Pending PR1')
  })
})
