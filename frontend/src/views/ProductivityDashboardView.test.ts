import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import DashboardView from './ProductivityDashboardView.vue'

const {
  listOrganizationLists,
  listOrganizationFields,
  listProductivityDashboards,
  getProductivityDashboard,
  createProductivityDashboard,
} = vi.hoisted(() => ({
  listOrganizationLists: vi.fn(),
  listOrganizationFields: vi.fn(),
  listProductivityDashboards: vi.fn(),
  getProductivityDashboard: vi.fn(),
  createProductivityDashboard: vi.fn(),
}))

vi.mock('@/lib/api', () => ({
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
    listOrganizationFields,
    listProductivityDashboards,
    getProductivityDashboard,
    createProductivityDashboard,
  },
}))
vi.mock('vue-router', () => ({ useRoute: () => ({ query: {} }) }))

describe('ProductivityDashboardView', () => {
  beforeEach(() => {
    listOrganizationLists
      .mockReset()
      .mockResolvedValue([{ id: 'list-1', name: 'Achats', domain: 'purchases' }])
    listOrganizationFields
      .mockReset()
      .mockResolvedValue([
        { id: 'budget', listId: 'list-1', name: 'Budget', type: 'amount', version: 1 },
      ])
    listProductivityDashboards.mockReset().mockResolvedValue([])
    getProductivityDashboard.mockReset().mockResolvedValue({
      dashboard: { id: 'dashboard-1', name: 'Achats' },
      widgets: [
        { id: 'count', title: 'Éléments à suivre', kind: 'count', count: 4 },
        { id: 'progress', title: 'Progression', kind: 'progress', progress: 25 },
      ],
    })
    createProductivityDashboard.mockReset().mockResolvedValue({
      id: 'dashboard-1',
      ownerId: 'owner',
      name: 'Mon tableau de bord',
      listIds: ['list-1'],
      widgets: [],
      version: 1,
    })
  })

  it('ne rend pas de second repère main dans celui de la coque', () => {
    expect(mount(DashboardView).find('main').exists()).toBe(false)
  })

  it('crée une synthèse de liste et affiche les métriques serveur', async () => {
    const wrapper = mount(DashboardView)
    await flushPromises()
    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'Créer le tableau de bord')!
      .trigger('click')
    await flushPromises()
    expect(createProductivityDashboard).toHaveBeenCalledWith(
      expect.objectContaining({
        listIds: ['list-1'],
        widgets: expect.arrayContaining([
          expect.objectContaining({ kind: 'count' }),
          expect.objectContaining({ kind: 'progress' }),
        ]),
      }),
    )
    expect(wrapper.text()).toContain('4 éléments')
    expect(wrapper.text()).toContain('25 %')
  })

  it('arrondit les valeurs numériques des widgets à deux décimales', async () => {
    listProductivityDashboards.mockResolvedValue([{ id: 'dashboard-1', name: 'Achats' }])
    getProductivityDashboard.mockResolvedValue({
      dashboard: { id: 'dashboard-1', name: 'Achats' },
      widgets: [
        { id: 'rank', title: 'Position moyenne', kind: 'average', value: 2517.3333333333335 },
      ],
    })
    const wrapper = mount(DashboardView)
    await flushPromises()
    expect(wrapper.text()).toMatch(/2\s517,33(?!\d)/)
  })

  it('configure les widgets somme, moyenne et répartition depuis les champs de la liste', async () => {
    const wrapper = mount(DashboardView)
    await flushPromises()
    await wrapper.get('input[value="sum"]').setValue(true)
    await wrapper.get('input[value="average"]').setValue(true)
    await wrapper.get('input[value="distribution"]').setValue(true)
    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'Créer le tableau de bord')!
      .trigger('click')
    await flushPromises()
    expect(createProductivityDashboard).toHaveBeenCalledWith(
      expect.objectContaining({
        widgets: expect.arrayContaining([
          expect.objectContaining({ kind: 'sum', field: 'budget' }),
          expect.objectContaining({ kind: 'average', field: 'budget' }),
          expect.objectContaining({ kind: 'distribution', field: 'status' }),
        ]),
      }),
    )
  })

  it('présente une erreur de chargement dimensionnée et permet de réessayer', async () => {
    listOrganizationLists.mockRejectedValueOnce(new Error('offline'))
    const wrapper = mount(DashboardView)
    await flushPromises()
    expect(wrapper.text()).toContain('Vous pouvez réessayer le chargement.')
    listOrganizationLists.mockResolvedValue([{ id: 'list-1', name: 'Achats', domain: 'purchases' }])
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })
})
