import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import PasskeysCard from './PasskeysCard.vue'
import { api, ApiError, type AccountPasskey } from '@/lib/api'

const existing: AccountPasskey = {
  id: 'key-1',
  displayName: 'Phone',
  createdAt: '2026-12-01T10:00:00Z',
  lastUsedAt: '2026-12-02T10:00:00Z',
}
const options = {
  challengeId: 'challenge-1',
  challenge: 'AQID',
  user: { id: 'BAUG', name: 'personne@example.test', displayName: 'Nobody' },
  rp: { id: 'girdra.test', name: 'Girdra' },
  pubKeyCredParams: [{ type: 'public-key' as const, alg: -7 }],
}

describe('management of passkeys', () => {
  let list: ReturnType<typeof vi.spyOn>
  let getOptions: ReturnType<typeof vi.spyOn>
  let verify: ReturnType<typeof vi.spyOn>
  let rename: ReturnType<typeof vi.spyOn>
  let remove: ReturnType<typeof vi.spyOn>

  beforeEach(() => {
    list = vi.spyOn(api, 'listAccountPasskeys').mockResolvedValue({ credentials: [] })
    getOptions = vi.spyOn(api, 'getPasskeyRegistrationOptions').mockResolvedValue(options)
    verify = vi.spyOn(api, 'verifyPasskeyRegistration').mockResolvedValue({ credential: existing })
    rename = vi.spyOn(api, 'renameAccountPasskey').mockResolvedValue(undefined)
    remove = vi.spyOn(api, 'deleteAccountPasskey').mockResolvedValue(undefined)
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    Object.defineProperty(navigator, 'credentials', {
      configurable: true,
      value: { create: vi.fn() },
    })
    class TestPublicKeyCredential {
      id = 'credential-id'
      rawId = Uint8Array.from([1, 2, 3]).buffer
      type = 'public-key'
      authenticatorAttachment = 'platform'
      response = {
        clientDataJSON: Uint8Array.from([4, 5]).buffer,
        attestationObject: Uint8Array.from([6, 7]).buffer,
        getTransports: () => ['internal'],
      }
      getClientExtensionResults = () => ({})
    }
    vi.stubGlobal('PublicKeyCredential', TestPublicKeyCredential)
  })

  afterEach(() => {
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
    Reflect.deleteProperty(navigator, 'credentials')
  })

  it('announces the loading then an empty state', async () => {
    let resolveList: ((value: { credentials: AccountPasskey[] }) => void) | undefined
    list.mockImplementation(
      () =>
        new Promise((resolve) => {
          resolveList = resolve
        }),
    )
    const wrapper = mount(PasskeysCard)
    expect(wrapper.get('[role="status"]').text()).toContain('Loading')
    resolveList?.({ credentials: [] })
    await flushPromises()
    expect(wrapper.text()).toContain('No passkeys.')
  })

  it('lets the member retry after a loading error', async () => {
    list.mockRejectedValueOnce(new Error('offline')).mockResolvedValue({ credentials: [] })
    const wrapper = mount(PasskeysCard)
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('Could not load')
    await wrapper
      .findAll('button')
      .find((button) => button.text().includes('Try again'))
      ?.trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('No passkeys.')
  })

  it('explains when the browser does not support passkeys', async () => {
    vi.stubGlobal('PublicKeyCredential', undefined)
    const wrapper = mount(PasskeysCard)
    await flushPromises()
    expect(wrapper.get('[role="status"]').text()).toContain('This browser cannot create passkeys.')
    expect(wrapper.get('#new-passkey-name').attributes('disabled')).toBeDefined()
  })

  it('creates and serializes a passkey after the challenge of the server', async () => {
    const create = navigator.credentials.create as ReturnType<typeof vi.fn>
    const created = new PublicKeyCredential() as PublicKeyCredential
    create.mockResolvedValue(created)
    list.mockResolvedValueOnce({ credentials: [] }).mockResolvedValue({ credentials: [existing] })
    const wrapper = mount(PasskeysCard)
    await flushPromises()
    await wrapper.get('#new-passkey-name').setValue('My phone')
    await wrapper.get('button').trigger('click')
    await flushPromises()

    expect(getOptions).toHaveBeenCalledOnce()
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({
        publicKey: expect.objectContaining({
          challenge: Uint8Array.from([1, 2, 3]).buffer,
        }),
      }),
    )
    expect(verify).toHaveBeenCalledWith({
      challengeId: 'challenge-1',
      displayName: 'My phone',
      credential: expect.objectContaining({
        rawId: 'AQID',
        response: { clientDataJSON: 'BAU', attestationObject: 'Bgc', transports: ['internal'] },
      }),
    })
    expect((wrapper.get('#passkey-key-1').element as HTMLInputElement).value).toBe('Phone')
  })

  it('shows the required reauthentication clearly before a change', async () => {
    list.mockResolvedValue({ credentials: [] })
    getOptions.mockRejectedValue(new ApiError('Session expired', 401))
    const wrapper = mount(PasskeysCard)
    await flushPromises()
    await wrapper.get('#new-passkey-name').setValue('My phone')
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(wrapper.get('[role="alert"]').text()).toContain('Sign in again')
  })

  it('renames or deletes a passkey from its accessible actions', async () => {
    list.mockResolvedValue({ credentials: [existing] })
    const wrapper = mount(PasskeysCard)
    await flushPromises()
    const keyInput = wrapper.get('#passkey-key-1')
    await keyInput.setValue('New name')
    await wrapper
      .findAll('button')
      .find((button) => button.text().includes('Rename'))
      ?.trigger('click')
    await flushPromises()
    expect(rename).toHaveBeenCalledWith('key-1', 'New name')

    await wrapper
      .findAll('button')
      .find((button) => button.text().includes('Delete'))
      ?.trigger('click')
    await flushPromises()
    expect(remove).toHaveBeenCalledWith('key-1')
    expect(window.confirm).toHaveBeenCalled()
  })
})
