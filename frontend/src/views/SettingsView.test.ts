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
  it('retire le fournisseur OIDC sans exiger ses champs', async () => {
    const wrapper = mount(SettingsView)
    await flushPromises()
    const toggle = wrapper
      .findAll('label')
      .find((label) => label.text().includes('Proposer la connexion avec un fournisseur OIDC'))!
    await toggle.get('input').setValue(false)
    expect(wrapper.text()).not.toContain('Identifiant client')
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
  it('configure un autre fournisseur OIDC avec son secret', async () => {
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
    await field('Proposer la connexion').setValue(true)
    expect((field('Adresse de redirection').element as HTMLInputElement).value).toBe(
      'https://girdra.test/api/auth/callback',
    )
    await field('Émetteur').setValue('https://id.example')
    await field('Identifiant client').setValue('client')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.text()).toContain('Saisissez le secret client du fournisseur OIDC.')
    expect(api.updateRuntimeSettings).not.toHaveBeenCalled()

    await field('Remplacer le secret').setValue()
    await wrapper.get('[aria-label="Nouveau secret client OIDC"]').setValue('secret')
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
