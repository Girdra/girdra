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

describe('paramètres runtime', () => {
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
  it('affiche les sessions, clients MCP et le journal d’audit', async () => {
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
    expect(wrapper.text()).toContain('Sessions actives')
    expect(wrapper.text()).toContain('Application : Chores')
    expect(wrapper.text()).toContain('Clients MCP autorisés')
    expect(wrapper.text()).toContain('Journal d’audit')
    expect(api.listAccountSessions).toHaveBeenCalledOnce()
    expect(api.listAuthorizedMcpClients).toHaveBeenCalledOnce()
    expect(api.listSecurityAudit).toHaveBeenCalledWith('')
  })
  it('ne révèle aucun secret et conserve explicitement les secrets par défaut', async () => {
    const wrapper = mount(SettingsView)
    await flushPromises()
    expect(wrapper.text()).not.toContain('nouveau-secret')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.text()).toContain('Serveur MCP')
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
  it('explique le stockage sur disque par défaut et signale un dossier inutilisable', async () => {
    const wrapper = mount(SettingsView)
    await flushPromises()
    expect(wrapper.text()).toContain('enregistrés sur le disque du serveur')
    expect(wrapper.text()).toContain('Utiliser un stockage objet compatible S3')
    expect(wrapper.text()).not.toContain('n’est pas accessible en écriture')

    vi.mocked(api.runtimeSettings).mockResolvedValue({ ...runtime, localStorageWritable: false })
    const broken = mount(SettingsView)
    await flushPromises()
    expect(broken.text()).toContain('Le dossier des fichiers n’est pas accessible en écriture')
  })
  it('signale une origine MCP manquante au lieu de bloquer le submit nativement', async () => {
    vi.mocked(api.runtimeSettings).mockResolvedValue({
      ...runtime,
      mcpAllowedOrigins: null,
    } as never)
    const wrapper = mount(SettingsView)
    await flushPromises()
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.text()).toContain('Saisissez au moins une origine cliente MCP autorisée.')
    expect(api.updateRuntimeSettings).not.toHaveBeenCalled()
    expect(window.confirm).not.toHaveBeenCalled()
  })
  it('confirme visuellement que la clé maître est enregistrée', async () => {
    const wrapper = mount(SettingsView)
    await flushPromises()
    expect(wrapper.get('[data-testid="connector-encryption-status"]').text()).toContain(
      'Configurée',
    )
    expect(wrapper.text()).toContain('enregistrée et validée par l’API')
  })
  it('refuse une clé maître trop courte avant le submit', async () => {
    const wrapper = mount(SettingsView)
    await flushPromises()
    await wrapper
      .get('textarea[placeholder="Clé aléatoire d’au moins 32 caractères"]')
      .setValue('trop-court')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.text()).toContain('au moins 32 caractères')
    expect(api.updateRuntimeSettings).not.toHaveBeenCalled()
  })
  it('avertit avant la rotation du secret de session', async () => {
    const wrapper = mount(SettingsView)
    await flushPromises()
    await wrapper.findAll('input[type="radio"][value="replace"]')[1]!.setValue()
    const input = wrapper.find('input[aria-label="Nouveau secret de session"]')
    await input.setValue('un-secret-de-session-suffisamment-long')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(window.confirm).toHaveBeenCalledWith(
      expect.stringContaining('déconnectera immédiatement'),
    )
  })
})
