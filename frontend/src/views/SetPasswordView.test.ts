import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createMemoryHistory, createRouter } from 'vue-router'
import { ApiError, api } from '@/lib/api'
import SetPasswordView from './SetPasswordView.vue'

const page = { template: '<div />' }
const assign = vi.fn()

async function mountView(hash: string) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/mot-de-passe', component: page },
      { path: '/connexion', component: page },
    ],
  })
  await router.push(`/mot-de-passe${hash}`)
  const wrapper = mount(SetPasswordView, { global: { plugins: [router] } })
  await flushPromises()
  return { wrapper, router }
}

async function choose(wrapper: Awaited<ReturnType<typeof mountView>>['wrapper'], value: string) {
  await wrapper.get('#new-password').setValue(value)
  await wrapper.get('#confirm-password').setValue(value)
  await wrapper.get('form').trigger('submit')
  await flushPromises()
}

describe('SetPasswordView', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    assign.mockReset()
    vi.stubGlobal('location', { origin: 'https://girdra.test', assign })
    vi.spyOn(api, 'inspectPasswordLink').mockResolvedValue({
      email: 'camille@girdra.test',
      purpose: 'invitation',
      expiresAt: '2027-01-07T10:00:00Z',
    })
  })

  it('lit le jeton, l’efface de l’adresse, puis connecte', async () => {
    const redeem = vi.spyOn(api, 'redeemPasswordLink').mockResolvedValue(undefined)
    const login = vi.spyOn(api, 'passwordLogin').mockResolvedValue({ authenticated: true })
    const { wrapper, router } = await mountView('#token')

    expect(api.inspectPasswordLink).toHaveBeenCalledWith('token')
    expect(router.currentRoute.value.fullPath).toBe('/mot-de-passe')
    expect(wrapper.text()).toContain('Vous êtes invité')
    expect(wrapper.get<HTMLInputElement>('#account-email').element.value).toBe(
      'camille@girdra.test',
    )

    await choose(wrapper, 'a long enough password')
    expect(redeem).toHaveBeenCalledWith('token', 'a long enough password')
    expect(login).toHaveBeenCalledWith({
      email: 'camille@girdra.test',
      password: 'a long enough password',
    })
    expect(assign).toHaveBeenCalledWith('/')
  })

  it('vérifie le mot de passe avant l’envoi', async () => {
    const redeem = vi.spyOn(api, 'redeemPasswordLink')
    const { wrapper } = await mountView('#token')
    await choose(wrapper, 'court')
    expect(wrapper.get('[role="alert"]').text()).toContain('au moins 12 caractères')

    await wrapper.get('#new-password').setValue('a long enough password')
    await wrapper.get('form').trigger('submit')
    expect(wrapper.get('[role="alert"]').text()).toContain('sont différents')
    expect(redeem).not.toHaveBeenCalled()
  })

  it('va à la connexion quand elle n’est pas possible aussitôt', async () => {
    vi.spyOn(api, 'redeemPasswordLink').mockResolvedValue(undefined)
    vi.spyOn(api, 'passwordLogin').mockRejectedValue(new ApiError('Limite', 429))
    const { wrapper, router } = await mountView('#token')
    await choose(wrapper, 'a long enough password')
    expect(router.currentRoute.value.fullPath).toBe('/connexion?info=mot-de-passe-enregistre')
  })

  it('explique un lien absent, expiré ou déjà utilisé', async () => {
    const missing = await mountView('')
    expect(missing.wrapper.find('[data-testid="password-link-invalid"]').exists()).toBe(true)
    expect(api.inspectPasswordLink).not.toHaveBeenCalled()

    vi.spyOn(api, 'redeemPasswordLink').mockRejectedValue(new ApiError('Introuvable', 404))
    const used = await mountView('#token')
    await choose(used.wrapper, 'a long enough password')
    expect(used.wrapper.find('[data-testid="password-link-invalid"]').exists()).toBe(true)

    vi.mocked(api.inspectPasswordLink).mockRejectedValue(new ApiError('Introuvable', 404))
    const expired = await mountView('#token')
    expect(expired.wrapper.find('[data-testid="password-link-invalid"]').exists()).toBe(true)
  })

  it('ouvre un autre lien collé dans le même onglet', async () => {
    const { router } = await mountView('#first')
    await router.push('/mot-de-passe#second')
    await flushPromises()
    expect(api.inspectPasswordLink).toHaveBeenLastCalledWith('second')
  })
})
