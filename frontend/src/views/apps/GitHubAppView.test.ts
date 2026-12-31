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
          { path: 'journal', component: { template: '<p>section journal</p>' } },
          { path: 'actions', component: { template: '<p>section Actions</p>' } },
          { path: 'connecteur', component: { template: '<p>section connecteur</p>' } },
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

  it('réunit les pull requests et le connecteur en sections adressables', async () => {
    const router = makeRouter()
    await router.push('/apps/github/connecteur')
    const wrapper = mount(
      { template: '<RouterView />' },
      { global: { plugins: [router], stubs: { RouterLink: false } } },
    )
    await flushPromises()

    expect(wrapper.find('h2').text()).toBe('GitHub')
    const tabs = wrapper.find('nav[aria-label="Sections de l’app GitHub"]').findAll('a')
    expect(tabs.map((tab) => [tab.text(), tab.attributes('href')])).toEqual([
      ['Pull requests', '/apps/github/pull-requests'],
      ['Journal', '/apps/github/journal'],
      ['Connecteur', '/apps/github/connecteur'],
    ])
    expect(wrapper.text()).toContain('section connecteur')
  })

  it('s’épingle dans la barre latérale depuis l’app', async () => {
    const router = makeRouter()
    await router.push('/apps/github/pull-requests')
    const wrapper = mount(
      { template: '<RouterView />' },
      { global: { plugins: [router], stubs: { RouterLink: false } } },
    )
    await flushPromises()

    const pin = wrapper.findAll('button').find((button) => button.text().includes('Épingler'))!
    await pin.trigger('click')
    await flushPromises()
    expect(mocks.updateAppPreferences).toHaveBeenCalledWith({ version: 1, pinned: ['github'] })
    expect(pin.text()).toContain('Désépingler')
  })
})
