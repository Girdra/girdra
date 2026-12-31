import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError, api } from '@/lib/api'
import SetupView from './SetupView.vue'

const ORIGIN = 'https://girdra.test'
const assign = vi.fn()

const VALID = {
  '#setup-code': 'SETUPCODE',
  '#setup-email': 'owner@girdra.test',
  '#setup-password': 'a long enough password',
  '#setup-confirmation': 'a long enough password',
}

async function submit(change: Record<string, string> = {}) {
  const wrapper = mount(SetupView)
  for (const [field, value] of Object.entries({ ...VALID, ...change })) {
    await wrapper.get(field).setValue(value)
  }
  await wrapper.get('form').trigger('submit')
  await flushPromises()
  return wrapper
}

describe('SetupView', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    assign.mockReset()
    vi.stubGlobal('location', { origin: ORIGIN, assign })
    vi.spyOn(api, 'completeSetup').mockResolvedValue(undefined)
    vi.spyOn(api, 'passwordLogin').mockResolvedValue({ authenticated: true })
  })

  it('creates the owner at the current address, then signs in', async () => {
    await submit()

    expect(api.completeSetup).toHaveBeenCalledWith({
      code: 'SETUPCODE',
      email: 'owner@girdra.test',
      password: 'a long enough password',
      publicAddress: ORIGIN,
      sampleData: false,
    })
    expect(api.passwordLogin).toHaveBeenCalledOnce()
    expect(assign).toHaveBeenCalledWith('/')
  })

  it('sends the person to another public address to sign in', async () => {
    const wrapper = await submit({ '#setup-address': 'https://Tasks.example:443/' })

    expect(api.completeSetup).toHaveBeenCalledWith(
      expect.objectContaining({ publicAddress: 'https://tasks.example' }),
    )
    expect(api.passwordLogin).not.toHaveBeenCalled()
    await wrapper.get('[data-testid="setup-done"] button').trigger('click')
    expect(assign).toHaveBeenCalledWith('https://tasks.example/connexion')
  })

  it('warns before the address changes', async () => {
    const wrapper = mount(SetupView)
    expect(wrapper.find('[data-testid="setup-other-address"]').exists()).toBe(false)
    await wrapper.get('#setup-address').setValue('https://tasks.example')
    expect(wrapper.get('[data-testid="setup-other-address"]').text()).toContain(ORIGIN)
  })

  it.each([
    ['#setup-code', ' ', 'setup code'],
    ['#setup-email', 'owner', 'e-mail'],
    ['#setup-password', 'short', 'at least 12'],
    ['#setup-confirmation', 'another password', 'different'],
    ['#setup-address', 'girdra.test', 'full address'],
    ['#setup-address', 'https://girdra.test/app', 'full address'],
  ])('checks %s before sending', async (field, value, message) => {
    const wrapper = await submit({ [field]: value })
    expect(wrapper.get('[data-testid="setup-error"]').text()).toContain(message)
    expect(api.completeSetup).not.toHaveBeenCalled()
  })

  it.each([
    [403, 'not the one in the API log'],
    [410, 'already set up'],
    [429, 'Too many attempts'],
    [422, 'server detail'],
    [500, 'Try again'],
  ])('explains a refusal with status %i', async (status, message) => {
    vi.mocked(api.completeSetup).mockRejectedValue(new ApiError('server detail', status))
    const wrapper = await submit()
    expect(wrapper.get('[data-testid="setup-error"]').text()).toContain(message)
    expect(wrapper.get<HTMLInputElement>('#setup-password').element.value).toBe(
      'a long enough password',
    )
  })
})
