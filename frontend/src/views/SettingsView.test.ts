import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import SettingsView from './SettingsView.vue'
import { api } from '@/lib/api'

const replace = vi.fn()
vi.mock('vue-router', () => ({ useRouter: () => ({ replace }) }))
vi.mock('@/lib/api', async (importOriginal) => {
  const original = await importOriginal<typeof import('@/lib/api')>()
  return {
    ...original,
    api: {
      ...original.api,
      runtimeSettings: vi.fn(),
      updateRuntimeSettings: vi.fn(),
      listAccountSessions: vi.fn().mockResolvedValue({ sessions: [] }),
      revokeAccountSession: vi.fn().mockResolvedValue(undefined),
      updateStatus: vi.fn().mockResolvedValue({ enabled: false }),
      portalPublications: vi.fn().mockResolvedValue([]),
      portalHosts: vi.fn().mockResolvedValue([]),
      listOrganizationSpaces: vi.fn().mockResolvedValue([]),
      listOrganizationFolders: vi.fn().mockResolvedValue([]),
      listOrganizationLists: vi.fn().mockResolvedValue([]),
      sampleData: vi.fn().mockResolvedValue({ items: 0 }),
      passwordStatus: vi.fn().mockResolvedValue({ configured: true }),
      listAccountPasskeys: vi.fn().mockResolvedValue({ credentials: [] }),
      getPasskeyRegistrationOptions: vi.fn(),
      verifyPasskeyRegistration: vi.fn(),
      renameAccountPasskey: vi.fn(),
      deleteAccountPasskey: vi.fn(),
      listAuthorizedMcpClients: vi.fn().mockResolvedValue({ clients: [] }),
      revokeAuthorizedMcpClient: vi.fn().mockResolvedValue(undefined),
      listSecurityAudit: vi.fn().mockResolvedValue({ events: [] }),
    },
  }
})
const runtime = {
  googleClientId: 'client',
  googleClientSecretConfigured: true,
  googleRedirectUrl: 'https://girdra.test/api/auth/callback',
  allowedGoogleEmail: 'owner@girdra.test',
  sessionSecretConfigured: true,
  appDomain: 'girdra.test',
  authDisabled: false,
  mcpEnabled: true,
  mcpPublicBaseUrl: 'https://girdra.test',
  mcpAllowedOrigins: ['https://claude.example'],
  mcpAccessTokenTtlSeconds: 900,
  mcpCodeTtlSeconds: 300,
  mcpRefreshTokenTtlSeconds: 2592000,
  mcpSessionTimeoutSeconds: 1800,
  objectStorageEnabled: false,
  objectStorageEndpoint: '',
  objectStorageRegion: '',
  objectStorageBucket: '',
  objectStoragePrefix: '',
  objectStorageAccessKeyId: '',
  objectStorageSecretConfigured: false,
  objectStorageUsePathStyle: true,
  marketDataEnabled: false,
  marketDataApiKeyConfigured: false,
  connectorEncryptionSecretConfigured: true,
  version: 2,
  activeVersion: 2,
  updatedAt: '2026-07-27T12:00:00Z',
  refresh: {},
}

describe('runtime settings', () => {
  beforeEach(() => {
    vi.mocked(api.runtimeSettings).mockResolvedValue(runtime)
    vi.mocked(api.updateRuntimeSettings).mockClear()
    vi.mocked(api.listAccountSessions).mockResolvedValue({ sessions: [] })
    vi.mocked(api.listAccountPasskeys).mockResolvedValue({ credentials: [] })
    vi.mocked(api.listAuthorizedMcpClients).mockResolvedValue({ clients: [] })
    vi.mocked(api.listSecurityAudit).mockResolvedValue({ events: [] })
    vi.mocked(api.updateRuntimeSettings).mockResolvedValue({
      ...runtime,
      version: 3,
      activeVersion: 3,
    })
    vi.spyOn(window, 'confirm').mockReturnValue(true)
    replace.mockReset()
  })
  it('shows one section at a time and remembers the last one opened', async () => {
    localStorage.clear()
    const wrapper = mount(SettingsView)
    await flushPromises()
    const shown = (name: string) =>
      !wrapper.get(`#settings-panel-${name}`).attributes('style')?.includes('none')
    expect(shown('general')).toBe(true)
    expect(shown('portal')).toBe(false)

    await wrapper.get('#settings-tab-portal').trigger('click')
    expect(shown('portal')).toBe(true)
    expect(shown('general')).toBe(false)
    expect(wrapper.get('#settings-tab-portal').attributes('aria-selected')).toBe('true')
    wrapper.unmount()

    const back = mount(SettingsView)
    await flushPromises()
    expect(back.get('#settings-panel-portal').attributes('style') ?? '').not.toContain('none')
    localStorage.clear()
  })
  it('shows the sessions, the MCP clients and the audit log', async () => {
    vi.mocked(api.listAccountSessions).mockResolvedValue({
      sessions: [
        {
          id: 'oidc:session-1',
          device: 'mobile',
          application: 'Chores',
          issuedAt: '2026-12-10T09:00:00Z',
          lastUsedAt: '2026-12-10T09:05:00Z',
        },
      ],
    })
    const wrapper = mount(SettingsView)
    await flushPromises()
    expect(wrapper.text()).toContain('Active sessions')
    expect(wrapper.text()).toContain('Application: Chores')
    expect(wrapper.text()).toContain('Authorized MCP clients')
    expect(wrapper.text()).toContain('Audit log')
    expect(api.listAccountSessions).toHaveBeenCalledOnce()
    expect(api.listAuthorizedMcpClients).toHaveBeenCalledOnce()
    expect(api.listSecurityAudit).toHaveBeenCalledWith('')
  })
  it('reveals no secret and keeps the secrets explicitly by default', async () => {
    const wrapper = mount(SettingsView)
    await flushPromises()
    expect(wrapper.text()).not.toContain('new-secret')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.text()).toContain('MCP server')
    expect(api.updateRuntimeSettings).toHaveBeenCalledWith(
      expect.objectContaining({
        googleClientSecret: { mode: 'keep' },
        sessionSecret: { mode: 'keep' },
        objectStorageSecretKey: { mode: 'keep' },
        mcpEnabled: true,
        mcpAllowedOrigins: ['https://claude.example'],
        mcpAccessTokenTtlSeconds: 900,
        version: 2,
      }),
    )
  })
  it('explains the default disk storage and reports a folder that cannot be used', async () => {
    const wrapper = mount(SettingsView)
    await flushPromises()
    expect(wrapper.text()).toContain('stored on the disk of the server')
    expect(wrapper.text()).toContain('Use S3-compatible object storage')
    expect(wrapper.text()).not.toContain('is not writable')

    vi.mocked(api.runtimeSettings).mockResolvedValue({ ...runtime, localStorageWritable: false })
    const broken = mount(SettingsView)
    await flushPromises()
    expect(broken.text()).toContain('The file folder is not writable')
  })
  it('removes the OIDC provider without requiring its fields', async () => {
    const wrapper = mount(SettingsView)
    await flushPromises()
    const toggle = wrapper
      .findAll('label')
      .find((label) => label.text().includes('Offer sign-in with an OIDC provider'))!
    await toggle.get('input').setValue(false)
    expect(wrapper.text()).not.toContain('Client ID')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    const update = vi.mocked(api.updateRuntimeSettings).mock.calls[0]![0]
    expect(update).toMatchObject({
      oidcIssuer: '',
      googleClientId: '',
      googleRedirectUrl: '',
      googleClientSecret: { mode: 'keep' },
    })
    expect(update).not.toHaveProperty('oidcEnabled')
  })
  it('configures another OIDC provider with its secret', async () => {
    vi.mocked(api.runtimeSettings).mockResolvedValue({
      ...runtime,
      googleClientId: '',
      googleClientSecretConfigured: false,
      googleRedirectUrl: '',
    })
    const wrapper = mount(SettingsView)
    await flushPromises()
    const field = (text: string) =>
      wrapper
        .findAll('label')
        .find((label) => label.text().includes(text))!
        .get('input')
    await field('Offer sign-in').setValue(true)
    expect((field('Redirect address').element as HTMLInputElement).value).toBe(
      'https://girdra.test/api/auth/callback',
    )
    await field('Issuer').setValue('https://id.example')
    await field('Client ID').setValue('client')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.text()).toContain('Enter the client secret of the OIDC provider.')
    expect(api.updateRuntimeSettings).not.toHaveBeenCalled()

    await field('Replace the secret').setValue()
    await wrapper.get('[aria-label="New OIDC client secret"]').setValue('secret')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(api.updateRuntimeSettings).toHaveBeenCalledWith(
      expect.objectContaining({
        oidcIssuer: 'https://id.example',
        googleClientId: 'client',
        googleClientSecret: { mode: 'replace', value: 'secret' },
      }),
    )
  })
  it('reports a missing MCP origin instead of blocking the submit natively', async () => {
    vi.mocked(api.runtimeSettings).mockResolvedValue({
      ...runtime,
      mcpAllowedOrigins: null,
    } as never)
    const wrapper = mount(SettingsView)
    await flushPromises()
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.text()).toContain('Enter at least one allowed MCP client origin.')
    expect(api.updateRuntimeSettings).not.toHaveBeenCalled()
    expect(window.confirm).not.toHaveBeenCalled()
  })
  it('confirms visibly that the master key is saved', async () => {
    const wrapper = mount(SettingsView)
    await flushPromises()
    expect(wrapper.get('[data-testid="connector-encryption-status"]').text()).toContain(
      'Configured',
    )
    expect(wrapper.text()).toContain('saved and validated by the API')
  })
  it('refuses a master key that is too short before the submit', async () => {
    const wrapper = mount(SettingsView)
    await flushPromises()
    await wrapper
      .get('textarea[placeholder="Random key of at least 32 characters"]')
      .setValue('too-short')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.text()).toContain('at least 32 characters')
    expect(api.updateRuntimeSettings).not.toHaveBeenCalled()
  })
  it('warns before the rotation of the session secret', async () => {
    const wrapper = mount(SettingsView)
    await flushPromises()
    await wrapper.findAll('input[type="radio"][value="replace"]')[1]!.setValue()
    const input = wrapper.find('input[aria-label="New session secret"]')
    await input.setValue('a-session-secret-that-is-long-enough')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(window.confirm).toHaveBeenCalledWith(expect.stringContaining('immediately signs out'))
  })
})
