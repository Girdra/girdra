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

  it('offers the password first and hides a missing provider', async () => {
    const wrapper = await mountView()
    expect(wrapper.findAll('input').map((input) => input.attributes('id'))).toEqual([
      'login-email',
      'login-password',
    ])
    expect(wrapper.text()).not.toContain('Google')
    expect(button(wrapper, 'Forgot your password?')).toBeUndefined()
  })

  it('stays usable when the list of sign-in methods is unavailable', async () => {
    const wrapper = await mountView(new ApiError('Panne', 500))
    expect(wrapper.find('#login-password').exists()).toBe(true)
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
  })

  it('names the configured provider and keeps the return address', async () => {
    route.query = { returnTo: '/oauth/oidc/authorize?client_id=x' }
    const wrapper = await mountView(methods({ oidc: { enabled: true, name: 'id.example' } }))
    await button(wrapper, 'Continue with id.example')!.trigger('click')
    expect(assign).toHaveBeenCalledWith(
      '/api/auth/login?returnTo=%2Foauth%2Foidc%2Fauthorize%3Fclient_id%3Dx',
    )
    expect(lastSignInMethod()).toBe('oidc')
  })

  it('signs in with the address and the password', async () => {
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
  ])('only follows the safe return addresses: %s', async (redirectTo, target) => {
    vi.spyOn(api, 'passwordLogin').mockResolvedValue({ redirectTo })
    await signIn(await mountView())
    expect(assign).toHaveBeenCalledWith(target)
  })

  it.each([
    [401, 'Wrong email address or password.'],
    [429, 'Too many sign-in attempts.'],
    [500, 'Panne'],
  ])('explains a failure %i', async (status, text) => {
    vi.spyOn(api, 'passwordLogin').mockRejectedValue(new ApiError('Panne', status))
    const wrapper = await mountView()
    await signIn(wrapper)
    expect(wrapper.get('[role="alert"]').text()).toContain(text)
    expect(wrapper.get<HTMLInputElement>('#login-password').element.value).toBe('')
    expect(assign).not.toHaveBeenCalled()
  })

  it('asks for a recovery link', async () => {
    const recover = vi.spyOn(api, 'requestPasswordRecovery').mockResolvedValue(undefined)
    const wrapper = await mountView(methods({ passwordRecovery: true }))
    await button(wrapper, 'Forgot your password?')!.trigger('click')
    await wrapper.get('#login-email').setValue('owner@girdra.test')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(recover).toHaveBeenCalledWith('owner@girdra.test')
    expect(wrapper.get('[role="status"]').text()).toContain('If this address has access')
  })

  it.each([
    [{ error: 'oidc-unavailable' }, 'does not respond'],
    [{ error: 'email-not-verified' }, 'has not verified'],
    [{ info: 'password-saved' }, 'Your password is saved'],
  ])('shows the message of %o', async (query, text) => {
    route.query = query
    expect((await mountView()).text()).toContain(text)
  })
})
