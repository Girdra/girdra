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
  it('affiche les versions du front et de l’API et recharge celle de l’API à l’ouverture', async () => {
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

  it('signale un front et une API qui ne viennent pas du même commit', async () => {
    state.api.value = '9f8e7d6'
    state.mismatch.value = true
    const wrapper = mountDrawer()
    await flushPromises()
    const alert = document.body.querySelector('[data-variant="warning"]')!
    expect(alert.textContent).toContain('pas sur le même commit')
    wrapper.unmount()
  })

  it('indique que la version de l’API est indisponible', async () => {
    state.api.value = null
    state.state.value = 'unavailable'
    const wrapper = mountDrawer()
    await flushPromises()
    expect(document.body.querySelector('[data-testid="api-version"]')!.textContent).toContain(
      'Indisponible',
    )
    wrapper.unmount()
  })

  it('propose l’accès aux paramètres au-dessus des versions', async () => {
    const wrapper = mountDrawer()
    await flushPromises()
    const link = document.body.querySelector(
      '[data-testid="profile-settings"]',
    ) as HTMLAnchorElement
    expect(link).not.toBeNull()
    expect(link.textContent).toContain('Paramètres')
    expect(
      link.compareDocumentPosition(document.body.querySelector('#profile-version-title')!),
    ).toBe(Node.DOCUMENT_POSITION_FOLLOWING)
    wrapper.unmount()
  })

  it('propose le code source de la version en service', async () => {
    state.front = '1.2.3+1a2b3c4d5e6f'
    const wrapper = mountDrawer()
    await flushPromises()
    const link = document.body.querySelector<HTMLAnchorElement>('[data-testid="source-code"]')!
    expect(link.href).toBe('https://github.com/NyeKo-ItL/girdra/tree/1a2b3c4d5e6f')
    wrapper.unmount()
  })

  it('permet de se déconnecter', async () => {
    const wrapper = mountDrawer()
    await flushPromises()
    const button = [...document.body.querySelectorAll('button')].find((item) =>
      item.textContent?.includes('Se déconnecter'),
    )!
    button.click()
    expect(wrapper.emitted('signOut')).toHaveLength(1)
    wrapper.unmount()
  })
})
