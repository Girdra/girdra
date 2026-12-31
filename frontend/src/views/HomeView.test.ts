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
      { id: 'tasks', name: 'Tâches', capability: 'managed', spaceId: 'work' },
      { id: 'projects', name: 'Projets', capability: 'managed', spaceId: 'home' },
      { id: 'projection', name: 'Projets', capability: 'projected', spaceId: 'work' },
    ])
    apiMocks.session.mockResolvedValue({
      authenticated: true,
      email: 'me@example.test',
      name: 'Moi',
    })
    apiMocks.listOrganizationSpaces.mockResolvedValue([{ id: 'home' }, { id: 'work' }])
    apiMocks.listOrganizationItems.mockImplementation(async (listId: string) =>
      listId === 'tasks'
        ? [
            {
              id: 'overdue',
              listId,
              title: 'Tâche en retard',
              dueAt: '2020-01-01T00:00:00Z',
              status: 'En cours',
              version: 1,
            },
            {
              id: 'mine',
              listId,
              title: 'Assigné à moi',
              dueAt: '2020-01-03T00:00:00Z',
              owner: 'moi',
              status: 'En cours',
              version: 1,
            },
            {
              id: 'unassigned',
              listId,
              title: 'Non assigné',
              dueAt: '2020-01-04T00:00:00Z',
              owner: '',
              status: 'En cours',
              version: 1,
            },
            {
              id: 'other',
              listId,
              title: 'Assigné à une autre personne',
              dueAt: '2020-01-05T00:00:00Z',
              owner: 'other@example.test',
              status: 'En cours',
              version: 1,
            },
          ]
        : listId === 'projection'
          ? [
              {
                id: 'projected-item',
                listId,
                title: 'Échéance projetée',
                dueAt: '2020-01-06T00:00:00Z',
                status: 'En cours',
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
                title: 'PR à examiner',
                dueAt: '2020-01-02T00:00:00Z',
                status: 'En cours',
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
      title: 'Échéance projetée',
      status: 'En cours',
      dueAt: '2020-01-06T00:00:00Z',
      version: 4,
    })
    apiMocks.completeOrganizationItem.mockResolvedValue({})
  })

  it('agrège les échéances multi-listes et les blocs à traiter depuis les read models', async () => {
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

    expect(wrapper.text()).toContain('Tâche en retard')
    expect(wrapper.text()).toContain('PR à examiner')
    expect(wrapper.text()).toContain('Assigné à moi')
    expect(wrapper.text()).toContain('Non assigné')
    expect(wrapper.text()).toContain('Échéance projetée')
    expect(wrapper.text()).toContain('Tâches ·')
    expect(wrapper.text()).toContain('Projets ·')
    expect(wrapper.text()).not.toContain('Assigné à une autre personne')
    expect(wrapper.text()).not.toContain('Paiements à vérifier')
    expect(wrapper.text()).toContain('Notifications non lues')
    expect(wrapper.text()).toContain('PR en attente')
    expect(apiMocks.listOrganizationItems).toHaveBeenCalledWith('tasks', false, { summary: true })
    expect(apiMocks.listOrganizationItems).toHaveBeenCalledWith('projection', false, {
      summary: true,
    })
    expect(wrapper.find('a[href="/listes?listId=tasks&item=overdue"]').exists()).toBe(true)
    expect(apiMocks.githubPullRequests).toHaveBeenCalledTimes(2)
    expect(wrapper.get('[aria-label="À traiter"]').text()).toContain('2')
  })

  it('termine la source canonique d’une échéance projetée', async () => {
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

    await wrapper.get('button[aria-label="Terminer Échéance projetée"]').trigger('click')
    await flushPromises()

    expect(apiMocks.getOrganizationItem).toHaveBeenCalledWith('source-task')
    expect(apiMocks.completeOrganizationItem).toHaveBeenCalledWith(
      'source-task',
      expect.objectContaining({ version: 4 }),
    )
  })

  it('reporte la source canonique d’une échéance projetée', async () => {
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

    await wrapper.get('button[aria-label="Reporter Échéance projetée d’un jour"]').trigger('click')
    await flushPromises()

    expect(apiMocks.getOrganizationItem).toHaveBeenCalledWith('source-task')
    expect(apiMocks.saveOrganizationItem).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'source-task', listId: 'projects' }),
      { dueAt: '2020-01-07T00:00:00.000Z' },
    )
  })

  it('enregistre sur le serveur la sélection et l’ordre des widgets', async () => {
    const wrapper = mount(HomeView, {
      global: {
        stubs: {
          RouterLink: { template: '<a><slot /></a>' },
        },
      },
    })
    await flushPromises()
    await wrapper.get('button[aria-expanded]').trigger('click')
    await wrapper.get('button[aria-label="Descendre Échéances"]').trigger('click')
    await flushPromises()

    expect(apiMocks.updateAppPreferences).toHaveBeenCalledWith({
      version: 1,
      home: { widgets: ['to-process', 'deadlines'] },
    })
    expect(
      wrapper
        .findAll('section[aria-label="Échéances"], section[aria-label="À traiter"]')
        .map((section) => section.attributes('aria-label')),
    ).toEqual(['À traiter', 'Échéances'])
  })

  it('recharge la version et les widgets serveur après un conflit de préférence', async () => {
    apiMocks.updateAppPreferences.mockRejectedValueOnce(new apiMocks.ApiError('Conflit', 409))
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
    await wrapper.get('button[aria-label="Descendre Échéances"]').trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('Les préférences ont changé dans une autre session')
    expect((wrapper.get('input[type="checkbox"]').element as HTMLInputElement).checked).toBe(false)
    await wrapper.get('input[type="checkbox"]').trigger('change')
    await flushPromises()
    expect(apiMocks.updateAppPreferences).toHaveBeenLastCalledWith({
      version: 4,
      home: { widgets: ['to-process', 'deadlines'] },
    })
  })

  it('affiche les Pull Requests indisponibles si la lecture échoue dans un espace', async () => {
    apiMocks.githubPullRequests.mockImplementation(async (spaceId: string) => {
      if (spaceId === 'work') throw new Error('GitHub indisponible')
      return [{ id: 'home-pr', draft: false, reviewState: 'pending' }]
    })
    const wrapper = mount(HomeView, {
      global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } },
    })
    await flushPromises()

    expect(wrapper.text()).toContain('Indisponible')
    expect(wrapper.text()).toContain(
      'Impossible de charger les Pull Requests dans tous les espaces',
    )
    expect(wrapper.get('[aria-label="À traiter"]').text()).not.toContain('PR en attente1')
  })
})
