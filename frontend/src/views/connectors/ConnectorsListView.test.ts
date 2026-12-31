import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import ConnectorsListView from './ConnectorsListView.vue'

const mocks = vi.hoisted(() => ({ connectors: vi.fn() }))
vi.mock('@/lib/api', () => ({ api: mocks }))

const mountView = async () => {
  const wrapper = mount(ConnectorsListView, {
    global: {
      stubs: { RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' } },
    },
  })
  await flushPromises()
  return wrapper
}

beforeEach(() => mocks.connectors.mockReset())

describe('ConnectorsListView', () => {
  it('lists the connectors with their status and opens the dedicated screen', async () => {
    mocks.connectors.mockResolvedValue([
      { id: 'c1', provider: 'github', status: 'active', config: {} },
    ])
    const wrapper = await mountView()
    const rows = wrapper.findAll('ul[aria-label="Connectors"] li')
    expect(rows).toHaveLength(1)
    expect(rows[0]!.text()).toContain('GitHub')
    expect(rows[0]!.text()).toContain('1 connector')
    expect(rows[0]!.text()).toContain('Connected')
    expect(rows[0]!.find('a').attributes('href')).toBe('/apps/github/connector')
  })

  it('lets the accessible name of the link come from its visible text', async () => {
    mocks.connectors.mockResolvedValue([])
    const wrapper = await mountView()
    expect(wrapper.get('ul[aria-label="Connectors"] a').attributes('aria-label')).toBeUndefined()
  })

  it('shows a provider that is not configured', async () => {
    mocks.connectors.mockResolvedValue([])
    const wrapper = await mountView()
    expect(wrapper.text()).toContain('No connectors')
    expect(wrapper.text()).toContain('Not configured')
  })

  it('offers to retry after a loading error', async () => {
    mocks.connectors.mockRejectedValueOnce(new Error('Server unavailable'))
    const wrapper = await mountView()
    expect(wrapper.text()).toContain('Server unavailable')
    mocks.connectors.mockResolvedValue([])
    await wrapper
      .findAll('button')
      .find((b) => b.text() === 'Try again')!
      .trigger('click')
    await flushPromises()
    expect(mocks.connectors).toHaveBeenCalledTimes(2)
    expect(wrapper.text()).not.toContain('Server unavailable')
  })
})
