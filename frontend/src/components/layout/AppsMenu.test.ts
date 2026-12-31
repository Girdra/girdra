import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'

const mocks = vi.hoisted(() => ({
  appPreferences: vi.fn(),
  updateAppPreferences: vi.fn(),
}))
vi.mock('@/lib/api', () => ({
  ApiError: class ApiError extends Error {},
  api: mocks,
  listSavedViews: vi.fn().mockResolvedValue([]),
  createSavedView: vi.fn(),
  archiveSavedView: vi.fn(),
}))

const { resetAppPinsForTest } = await import('@/composables/useAppPins')
const AppSidebar = (await import('./AppSidebar.vue')).default

const router = createRouter({
  history: createMemoryHistory(),
  routes: [{ path: '/:pathMatch(.*)*', component: { template: '<div />' } }],
})

async function mountSidebar() {
  const wrapper = mount(AppSidebar, {
    props: { collapsed: false, unread: 0, user: { name: 'Ada' } },
    global: {
      plugins: [router],
      stubs: { WorkspaceTree: true, RouterLink: false },
    },
    attachTo: document.body,
  })
  await flushPromises()
  return wrapper
}

describe('Apps menu of the rail', () => {
  beforeEach(() => {
    resetAppPinsForTest()
    document.body.innerHTML = ''
    mocks.appPreferences.mockReset()
    mocks.updateAppPreferences.mockReset()
  })

  it('shows the pinned apps in the rail', async () => {
    mocks.appPreferences.mockResolvedValue({ version: 2, pinned: ['github'] })
    const wrapper = await mountSidebar()
    const pinned = wrapper.find('nav[aria-label="Pinned apps"]').findAll('a')
    expect(pinned.map((link) => link.attributes('href'))).toEqual(['/apps/github'])
    expect(pinned[0]!.attributes('aria-label')).toBe('GitHub')
    wrapper.unmount()
  })

  it('pins an app from the Apps menu', async () => {
    mocks.appPreferences.mockResolvedValue({ version: 1, pinned: [] })
    mocks.updateAppPreferences.mockResolvedValue({ version: 2, pinned: ['github'] })
    const wrapper = await mountSidebar()
    expect(wrapper.find('nav[aria-label="Pinned apps"]').exists()).toBe(false)

    await wrapper.find('button[aria-label="Apps"]').trigger('click')
    await flushPromises()
    const pin = document.body.querySelector<HTMLButtonElement>(
      'button[aria-label="Pin GitHub to the sidebar"]',
    )
    expect(pin).not.toBeNull()
    expect(document.body.querySelector('a[href="/apps"]')?.textContent).toContain('All apps')
    pin!.click()
    await flushPromises()

    expect(mocks.updateAppPreferences).toHaveBeenCalledWith({ version: 1, pinned: ['github'] })
    expect(wrapper.find('nav[aria-label="Pinned apps"] a').attributes('href')).toBe('/apps/github')
    wrapper.unmount()
  })

  it('keeps the apps in the mobile drawer, without a rail', async () => {
    mocks.appPreferences.mockResolvedValue({ version: 2, pinned: ['github'] })
    const wrapper = mount(AppSidebar, {
      props: { collapsed: false, unread: 0, user: { name: 'Ada' }, rail: false },
      global: { plugins: [router], stubs: { WorkspaceTree: true, RouterLink: false } },
    })
    await flushPromises()
    const links = wrapper.find('nav[aria-label="Apps"]').findAll('a')
    expect(links.map((link) => link.attributes('href'))).toEqual(['/apps/github', '/apps'])
    expect(wrapper.find('button[aria-label="Apps"]').exists()).toBe(false)
  })
})
