import { flushPromises, mount } from '@vue/test-utils'
import { computed, ref } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vitest'
import ProfileDrawer from './ProfileDrawer.vue'

const versions = vi.hoisted(() => ({ load: vi.fn() }))
const state = vi.hoisted(() => ({
  front: '1a2b3c4',
  api: { value: '1a2b3c4' as string | null },
  state: { value: 'ready' },
  mismatch: { value: false },
}))
vi.mock('@/composables/useAppVersions', () => ({
  useAppVersions: () => ({
    front: state.front,
    api: ref(state.api.value),
    state: ref(state.state.value),
    mismatch: computed(() => state.mismatch.value),
    load: versions.load,
  }),
}))

const mountDrawer = (open = true) =>
  mount(ProfileDrawer, {
    attachTo: document.body,
    props: { open, user: { name: 'Ada Lovelace', email: 'ada@girdra.test' } },
  })

afterEach(() => {
  document.body.innerHTML = ''
  versions.load.mockReset()
  state.front = '1a2b3c4'
  state.api.value = '1a2b3c4'
  state.state.value = 'ready'
  state.mismatch.value = false
})

describe('ProfileDrawer', () => {
  it('shows the versions of the web app and the API and reads the API one again when it opens', async () => {
    const wrapper = mountDrawer(false)
    await wrapper.setProps({ open: true })
    await flushPromises()
    expect(versions.load).toHaveBeenCalledTimes(1)
    const body = document.body
    expect(body.querySelector('[data-testid="front-version"]')!.textContent!.trim()).toBe('1a2b3c4')
    expect(body.querySelector('[data-testid="api-version"]')!.textContent!.trim()).toBe('1a2b3c4')
    expect(body.querySelector('[data-variant="warning"]')).toBeNull()
    wrapper.unmount()
  })

  it('reports a web app and an API that do not come from the same commit', async () => {
    state.api.value = '9f8e7d6'
    state.mismatch.value = true
    const wrapper = mountDrawer()
    await flushPromises()
    const alert = document.body.querySelector('[data-variant="warning"]')!
    expect(alert.textContent).toContain('do not run the same version')
    wrapper.unmount()
  })

  it('tells that the version of the API is unavailable', async () => {
    state.api.value = null
    state.state.value = 'unavailable'
    const wrapper = mountDrawer()
    await flushPromises()
    expect(document.body.querySelector('[data-testid="api-version"]')!.textContent).toContain(
      'Unavailable',
    )
    wrapper.unmount()
  })

  it('offers the settings above the versions', async () => {
    const wrapper = mountDrawer()
    await flushPromises()
    const link = document.body.querySelector(
      '[data-testid="profile-settings"]',
    ) as HTMLAnchorElement
    expect(link).not.toBeNull()
    expect(link.textContent).toContain('Settings')
    expect(
      link.compareDocumentPosition(document.body.querySelector('#profile-version-title')!),
    ).toBe(Node.DOCUMENT_POSITION_FOLLOWING)
    wrapper.unmount()
  })

  it('links to the source code of the running version', async () => {
    state.front = '1.2.3+1a2b3c4d5e6f'
    const wrapper = mountDrawer()
    await flushPromises()
    const link = document.body.querySelector<HTMLAnchorElement>('[data-testid="source-code"]')!
    expect(link.href).toBe('https://github.com/NyeKo-ItL/girdra/tree/1a2b3c4d5e6f')
    wrapper.unmount()
  })

  it('lets the member sign out', async () => {
    const wrapper = mountDrawer()
    await flushPromises()
    const button = [...document.body.querySelectorAll('button')].find((item) =>
      item.textContent?.includes('Sign out'),
    )!
    button.click()
    expect(wrapper.emitted('signOut')).toHaveLength(1)
    wrapper.unmount()
  })
})
