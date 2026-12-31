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

describe('menu Apps du rail', () => {
  beforeEach(() => {
    resetAppPinsForTest()
    document.body.innerHTML = ''
    mocks.appPreferences.mockReset()
    mocks.updateAppPreferences.mockReset()
  })

  it('affiche les apps épinglées dans le rail', async () => {
    mocks.appPreferences.mockResolvedValue({ version: 2, pinned: ['github'] })
    const wrapper = await mountSidebar()
    const pinned = wrapper.find('nav[aria-label="Apps épinglées"]').findAll('a')
    expect(pinned.map((link) => link.attributes('href'))).toEqual(['/apps/github'])
    expect(pinned[0]!.attributes('aria-label')).toBe('GitHub')
    wrapper.unmount()
  })

  it('épingle une app depuis le menu Apps', async () => {
    mocks.appPreferences.mockResolvedValue({ version: 1, pinned: [] })
    mocks.updateAppPreferences.mockResolvedValue({ version: 2, pinned: ['github'] })
    const wrapper = await mountSidebar()
    expect(wrapper.find('nav[aria-label="Apps épinglées"]').exists()).toBe(false)

    await wrapper.find('button[aria-label="Apps"]').trigger('click')
    await flushPromises()
    const pin = document.body.querySelector<HTMLButtonElement>(
      'button[aria-label="Épingler GitHub dans la barre latérale"]',
    )
    expect(pin).not.toBeNull()
    expect(document.body.querySelector('a[href="/apps"]')?.textContent).toContain('Toutes les apps')
    pin!.click()
    await flushPromises()

    expect(mocks.updateAppPreferences).toHaveBeenCalledWith({ version: 1, pinned: ['github'] })
    expect(wrapper.find('nav[aria-label="Apps épinglées"] a').attributes('href')).toBe(
      '/apps/github',
    )
    wrapper.unmount()
  })

  it('garde les apps dans le tiroir mobile, sans rail', async () => {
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
