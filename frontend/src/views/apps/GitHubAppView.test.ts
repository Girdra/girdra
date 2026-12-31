import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'

const mocks = vi.hoisted(() => ({
  appPreferences: vi.fn(),
  updateAppPreferences: vi.fn(),
}))
vi.mock('@/lib/api', () => ({ ApiError: class ApiError extends Error {}, api: mocks }))

const { resetAppPinsForTest } = await import('@/composables/useAppPins')
const GitHubAppView = (await import('./GitHubAppView.vue')).default

function makeRouter() {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      {
        path: '/apps/github',
        component: GitHubAppView,
        children: [
          { path: 'pull-requests', component: { template: '<p>section PR</p>' } },
          { path: 'log', component: { template: '<p>section log</p>' } },
          { path: 'actions', component: { template: '<p>section Actions</p>' } },
          { path: 'connector', component: { template: '<p>section connector</p>' } },
        ],
      },
      { path: '/:pathMatch(.*)*', component: { template: '<div />' } },
    ],
  })
}

describe('GitHubAppView', () => {
  beforeEach(() => {
    resetAppPinsForTest()
    mocks.appPreferences.mockReset().mockResolvedValue({ version: 1, pinned: [] })
    mocks.updateAppPreferences.mockReset().mockResolvedValue({ version: 2, pinned: ['github'] })
  })

  it('gathers the pull requests and the connector in sections with addresses', async () => {
    const router = makeRouter()
    await router.push('/apps/github/connector')
    const wrapper = mount(
      { template: '<RouterView />' },
      { global: { plugins: [router], stubs: { RouterLink: false } } },
    )
    await flushPromises()

    expect(wrapper.find('h2').text()).toBe('GitHub')
    const tabs = wrapper.find('nav[aria-label="Sections of the GitHub app"]').findAll('a')
    expect(tabs.map((tab) => [tab.text(), tab.attributes('href')])).toEqual([
      ['Pull requests', '/apps/github/pull-requests'],
      ['Log', '/apps/github/log'],
      ['Connector', '/apps/github/connector'],
    ])
    expect(wrapper.text()).toContain('section connector')
  })

  it('can be pinned to the sidebar from the app', async () => {
    const router = makeRouter()
    await router.push('/apps/github/pull-requests')
    const wrapper = mount(
      { template: '<RouterView />' },
      { global: { plugins: [router], stubs: { RouterLink: false } } },
    )
    await flushPromises()

    const pin = wrapper.findAll('button').find((button) => button.text().includes('Pin'))!
    await pin.trigger('click')
    await flushPromises()
    expect(mocks.updateAppPreferences).toHaveBeenCalledWith({ version: 1, pinned: ['github'] })
    expect(pin.text()).toContain('Unpin')
  })
})
