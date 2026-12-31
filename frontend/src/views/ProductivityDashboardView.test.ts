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
      .mockResolvedValue([{ id: 'list-1', name: 'Purchases', domain: 'purchases' }])
    listOrganizationFields
      .mockReset()
      .mockResolvedValue([
        { id: 'budget', listId: 'list-1', name: 'Budget', type: 'amount', version: 1 },
      ])
    listProductivityDashboards.mockReset().mockResolvedValue([])
    getProductivityDashboard.mockReset().mockResolvedValue({
      dashboard: { id: 'dashboard-1', name: 'Purchases' },
      widgets: [
        { id: 'count', title: 'Items to follow', kind: 'count', count: 4 },
        { id: 'progress', title: 'Progress', kind: 'progress', progress: 25 },
      ],
    })
    createProductivityDashboard.mockReset().mockResolvedValue({
      id: 'dashboard-1',
      ownerId: 'owner',
      name: 'My dashboard',
      listIds: ['list-1'],
      widgets: [],
      version: 1,
    })
  })

  it('renders no second main landmark inside the one of the shell', () => {
    expect(mount(DashboardView).find('main').exists()).toBe(false)
  })

  it('creates a list summary and shows the server metrics', async () => {
    const wrapper = mount(DashboardView)
    await flushPromises()
    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'Create the dashboard')!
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
    expect(wrapper.text()).toContain('4 items')
    expect(wrapper.text()).toContain('25%')
  })

  it('rounds the numeric values of the widgets to two decimals', async () => {
    listProductivityDashboards.mockResolvedValue([{ id: 'dashboard-1', name: 'Purchases' }])
    getProductivityDashboard.mockResolvedValue({
      dashboard: { id: 'dashboard-1', name: 'Purchases' },
      widgets: [
        { id: 'rank', title: 'Position moyenne', kind: 'average', value: 2517.3333333333335 },
      ],
    })
    const wrapper = mount(DashboardView)
    await flushPromises()
    expect(wrapper.text()).toMatch(/2,517\.33(?!\d)/)
  })

  it('configures the sum, average and distribution widgets from the fields of the list', async () => {
    const wrapper = mount(DashboardView)
    await flushPromises()
    await wrapper.get('input[value="sum"]').setValue(true)
    await wrapper.get('input[value="average"]').setValue(true)
    await wrapper.get('input[value="distribution"]').setValue(true)
    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'Create the dashboard')!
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

  it('says why Sum and Average are disabled and drops them when they become impossible', async () => {
    listOrganizationLists.mockResolvedValue([
      { id: 'list-1', name: 'Purchases', domain: 'purchases' },
      { id: 'list-2', name: 'Trips', domain: 'tasks' },
    ])
    listOrganizationFields.mockImplementation(async (id: string) =>
      id === 'list-1'
        ? [{ id: 'budget', listId: 'list-1', name: 'Budget', type: 'amount', version: 1 }]
        : [],
    )
    const wrapper = mount(DashboardView)
    await flushPromises()
    expect(wrapper.find('#dashboard-numeric-hint').exists()).toBe(false)
    await wrapper.get('input[value="sum"]').setValue(true)

    await wrapper.get('input[value="list-2"]').setValue(true)
    await flushPromises()
    expect(wrapper.get('#dashboard-numeric-hint').text()).toContain('Sum and Average need')
    expect(wrapper.find('fieldset[aria-describedby="dashboard-numeric-hint"]').exists()).toBe(true)
    const sum = wrapper.get<HTMLInputElement>('input[value="sum"]').element
    expect([sum.disabled, sum.checked]).toEqual([true, false])
  })

  it('presents a sized loading error and lets the user retry', async () => {
    listOrganizationLists.mockRejectedValueOnce(new Error('offline'))
    const wrapper = mount(DashboardView)
    await flushPromises()
    expect(wrapper.text()).toContain('You can try to load it again.')
    listOrganizationLists.mockResolvedValue([
      { id: 'list-1', name: 'Purchases', domain: 'purchases' },
    ])
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })
})
