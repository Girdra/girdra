import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { reactive } from 'vue'
import { ApiError, api } from '@/lib/api'
import { lastSignInMethod } from '@/lib/signIn'
import type { SignInMethods } from '@/types/api'
import LoginView from './LoginView.vue'

const route = reactive<{ query: Record<string, string> }>({ query: {} })
vi.mock('vue-router', () => ({ useRoute: () => route }))

const assign = vi.fn()
const methods = (overrides: Partial<SignInMethods> = {}): SignInMethods => ({
  password: true,
  passkey: true,
  oidc: { enabled: false },
  passwordRecovery: false,
  ...overrides,
})

async function mountView(value: SignInMethods | Error = methods()) {
  const mocked = vi.spyOn(api, 'signInMethods')
  if (value instanceof Error) mocked.mockRejectedValue(value)
  else mocked.mockResolvedValue(value)
  const wrapper = mount(LoginView)
  await flushPromises()
  return wrapper
}
type Wrapper = Awaited<ReturnType<typeof mountView>>
const button = (wrapper: Wrapper, text: string) =>
  wrapper.findAll('button').find((entry) => entry.text().includes(text))

async function signIn(wrapper: Wrapper) {
  await wrapper.get('#login-email').setValue(' owner@girdra.test ')
  await wrapper.get('#login-password').setValue('a long enough password')
  await wrapper.get('form').trigger('submit')
  await flushPromises()
}

describe('LoginView', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    route.query = {}
    localStorage.clear()
    assign.mockReset()
    vi.stubGlobal('location', { origin: 'https://girdra.test', assign })
  })

  it('propose le mot de passe d’abord et masque un fournisseur absent', async () => {
    const wrapper = await mountView()
    expect(wrapper.findAll('input').map((input) => input.attributes('id'))).toEqual([
      'login-email',
      'login-password',
    ])
    expect(wrapper.text()).not.toContain('Google')
    expect(button(wrapper, 'Mot de passe oublié')).toBeUndefined()
  })

  it('reste utilisable quand la liste des moyens est indisponible', async () => {
    const wrapper = await mountView(new ApiError('Panne', 500))
    expect(wrapper.find('#login-password').exists()).toBe(true)
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('nomme le fournisseur configuré et garde le retour', async () => {
    route.query = { returnTo: '/oauth/oidc/authorize?client_id=x' }
    const wrapper = await mountView(methods({ oidc: { enabled: true, name: 'id.example' } }))
    await button(wrapper, 'Continuer avec id.example')!.trigger('click')
    expect(assign).toHaveBeenCalledWith(
      '/api/auth/login?returnTo=%2Foauth%2Foidc%2Fauthorize%3Fclient_id%3Dx',
    )
    expect(lastSignInMethod()).toBe('oidc')
  })

  it('connecte avec l’adresse et le mot de passe', async () => {
    const login = vi.spyOn(api, 'passwordLogin').mockResolvedValue({ authenticated: true })
    await signIn(await mountView())
    expect(login).toHaveBeenCalledWith({
      email: 'owner@girdra.test',
      password: 'a long enough password',
    })
    expect(assign).toHaveBeenCalledWith('/')
    expect(lastSignInMethod()).toBe('password')
  })

  it.each([
    ['/oauth/authorize?client_id=x', '/oauth/authorize?client_id=x'],
    ['https://evil.example/oauth/authorize', '/'],
  ])('ne suit que les retours sûrs : %s', async (redirectTo, target) => {
    vi.spyOn(api, 'passwordLogin').mockResolvedValue({ redirectTo })
    await signIn(await mountView())
    expect(assign).toHaveBeenCalledWith(target)
  })

  it.each([
    [401, 'Adresse e-mail ou mot de passe incorrect.'],
    [429, 'Trop de tentatives de connexion.'],
    [500, 'Panne'],
  ])('explique un échec %i', async (status, text) => {
    vi.spyOn(api, 'passwordLogin').mockRejectedValue(new ApiError('Panne', status))
    const wrapper = await mountView()
    await signIn(wrapper)
    expect(wrapper.get('[role="alert"]').text()).toContain(text)
    expect(wrapper.get<HTMLInputElement>('#login-password').element.value).toBe('')
    expect(assign).not.toHaveBeenCalled()
  })

  it('demande un lien de récupération', async () => {
    const recover = vi.spyOn(api, 'requestPasswordRecovery').mockResolvedValue(undefined)
    const wrapper = await mountView(methods({ passwordRecovery: true }))
    await button(wrapper, 'Mot de passe oublié')!.trigger('click')
    await wrapper.get('#login-email').setValue('owner@girdra.test')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(recover).toHaveBeenCalledWith('owner@girdra.test')
    expect(wrapper.get('[role="status"]').text()).toContain('Si cette adresse a accès')
  })

  it.each([
    [{ erreur: 'oidc-indisponible' }, 'ne répond pas'],
    [{ erreur: 'email-non-verifie' }, 'n’a pas vérifié'],
    [{ info: 'mot-de-passe-enregistre' }, 'Votre mot de passe est enregistré'],
  ])('affiche le message de %o', async (query, text) => {
    route.query = query
    expect((await mountView()).text()).toContain(text)
  })
})
