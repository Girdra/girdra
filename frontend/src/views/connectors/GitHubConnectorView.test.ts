import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import ActionMenu from '@/components/ui/ActionMenu.vue'
import GitHubConnectorView from './GitHubConnectorView.vue'

const mocks = vi.hoisted(() => ({
  api: {
    connectors: vi.fn(),
    authorizeGitHubConnector: vi.fn(),
    githubConnectorInstallations: vi.fn(),
    githubConnectorRepositories: vi.fn(),
    configureGitHubConnector: vi.fn(),
    githubAppGrant: vi.fn(),
  },
  query: {} as Record<string, string>,
}))
vi.mock('@/lib/api', () => ({
  ApiError: class ApiError extends Error {},
  api: mocks.api,
}))
vi.mock('vue-router', async (original) => ({
  ...(await original<typeof import('vue-router')>()),
  useRoute: () => ({ query: mocks.query }),
}))

const connector = (extra: Record<string, unknown> = {}) => ({
  id: 'c1',
  workspaceId: '',
  provider: 'github',
  scope: 'user',
  status: 'pending',
  config: { appId: '42' },
  credentialsConfigured: [],
  version: 1,
  ...extra,
})

let wrapper: VueWrapper
const mountView = async () => {
  wrapper = mount(GitHubConnectorView, {
    global: {
      stubs: {
        RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' },
        GitHubRepositories: true,
      },
    },
  })
  await flushPromises()
  return wrapper
}

beforeEach(() => {
  for (const mock of Object.values(mocks.api)) mock.mockReset()
  mocks.api.githubAppGrant.mockResolvedValue({ checkable: false })
  mocks.query = {}
})

// Les panneaux sont téléportés dans la page : ils se retirent avec la vue.
afterEach(() => wrapper.unmount())

describe('GitHubConnectorView', () => {
  it('ne montre que les connecteurs GitHub, comme section de l’app GitHub', async () => {
    mocks.api.connectors.mockResolvedValue([
      connector(),
      connector({ id: 'c2', provider: 'autre', config: { appId: '99' } }),
    ])
    await mountView()
    // Le titre de page (h1) est celui de l'app ; l'écran du connecteur en est une section.
    expect(wrapper.find('h1').exists()).toBe(false)
    expect(wrapper.find('h2').text()).toBe('Connecteur')
    expect(wrapper.text()).toContain('Application 42')
    expect(wrapper.text()).not.toContain('Application 99')
    expect(wrapper.text()).toContain('À connecter')
  })

  it('revient dans l’app GitHub après l’autorisation OAuth', async () => {
    mocks.api.connectors.mockResolvedValue([connector()])
    mocks.api.authorizeGitHubConnector.mockRejectedValue(new Error('stop'))
    await mountView()
    await wrapper
      .findAll('button')
      .find((b) => b.text() === 'Connecter GitHub')!
      .trigger('click')
    await flushPromises()
    expect(mocks.api.authorizeGitHubConnector).toHaveBeenCalledWith('c1', '/apps/github/connecteur')
  })

  it('propose de connecter une App installée même après rechargement de la page', async () => {
    mocks.api.connectors.mockResolvedValue([
      connector({
        config: {
          appId: '42',
          installUrl: 'https://github.com/apps/girdra/installations/new',
          manifestPending: '',
        },
        credentialsConfigured: ['clientSecret', 'privateKey', 'webhookSecret'],
      }),
    ])
    await mountView()
    const labels = wrapper.findAll('button').map((b) => b.text())
    expect(labels).toContain('Installer sur GitHub')
    expect(labels).toContain('Connecter GitHub')
    expect(wrapper.text()).toContain('Une fois l’App installée sur GitHub')
  })

  it('ne propose pas de connecter un manifeste inachevé', async () => {
    mocks.api.connectors.mockResolvedValue([
      connector({ config: { appId: '42', manifestPending: 'true' } }),
    ])
    await mountView()
    expect(wrapper.findAll('button').map((b) => b.text())).not.toContain('Connecter GitHub')
  })

  it('explique une erreur de retour OAuth', async () => {
    mocks.query = { github: 'error', githubValue: 'oauth_exchange' }
    mocks.api.connectors.mockResolvedValue([connector()])
    await mountView()
    expect(wrapper.text()).toContain('GitHub a refusé l’échange du code d’autorisation.')
  })

  it('explique un échec d’enregistrement du manifeste faute de clé de chiffrement', async () => {
    mocks.query = {
      github: 'manifest-error',
      githubValue: 'encryption',
      githubApp: 'girdra-projects-girdra-example',
    }
    mocks.api.connectors.mockResolvedValue([])
    await mountView()
    expect(wrapper.text()).toContain('aucune clé de chiffrement des connecteurs n’est configurée')
    expect(wrapper.text()).toContain(
      'L’App « girdra-projects-girdra-example » a été créée sur GitHub',
    )
  })

  it('reprend le choix des dépôts au retour OAuth', async () => {
    mocks.query = { github: 'choose', githubValue: 'c1' }
    mocks.api.connectors.mockResolvedValue([connector({ credentialsConfigured: ['accessToken'] })])
    mocks.api.githubConnectorInstallations.mockResolvedValue([])
    await mountView()
    expect(mocks.api.githubConnectorInstallations).toHaveBeenCalledWith('c1')
    expect(document.body.textContent).toContain('Choisir l’installation et les dépôts')
  })

  it('garde cochés les dépôts déjà connectés quand on modifie la sélection', async () => {
    const value = connector({
      status: 'active',
      config: { appId: '42', installationId: '7', repositories: 'Acme/api,Acme/gone' },
      credentialsConfigured: ['accessToken'],
    })
    mocks.api.connectors.mockResolvedValue([value])
    mocks.api.githubConnectorInstallations.mockResolvedValue([
      { id: 6, login: 'other' },
      { id: 7, login: 'acme' },
    ])
    mocks.api.githubConnectorRepositories.mockResolvedValue([
      { id: 1, nodeId: 'R1', fullName: 'acme/api', private: true },
      { id: 2, nodeId: 'R2', fullName: 'acme/new', private: false },
    ])
    mocks.api.configureGitHubConnector.mockResolvedValue(value)
    await mountView()
    await wrapper
      .findAll('button')
      .find((item) => item.text() === 'Choisir les dépôts')!
      .trigger('click')
    await flushPromises()
    expect(mocks.api.githubConnectorRepositories).toHaveBeenCalledWith('c1', 7)
    // Un dépôt devenu inaccessible est annoncé avant d'être retiré.
    expect(document.body.textContent).toMatch(/1 dépôt\s+ne\s+sera\s+plus suivi\s+:\s+Acme\/gone/)

    document.body.querySelector<HTMLElement>('[role="checkbox"][aria-label="acme/new"]')!.click()
    await flushPromises()
    document.body.querySelector<HTMLElement>('[role="dialog"] button[type="submit"]')!.click()
    await flushPromises()
    expect(mocks.api.configureGitHubConnector).toHaveBeenCalledWith('c1', {
      version: 1,
      installationId: 7,
      repositories: ['acme/api', 'acme/new'],
    })
  })

  it('explique une première utilisation et ouvre la configuration', async () => {
    mocks.api.connectors.mockResolvedValue([])
    await mountView()
    expect(wrapper.text()).toContain('Aucun connecteur GitHub')
    await wrapper
      .findAll('button')
      .find((item) => item.text() === 'Configurer GitHub')!
      .trigger('click')
    await flushPromises()
    expect(document.body.textContent).toContain('Créer une App GitHub automatiquement')
  })

  it('ne remplit jamais les secrets enregistrés en modifiant l’application', async () => {
    mocks.api.connectors.mockResolvedValue([
      connector({ status: 'active', credentialsConfigured: ['accessToken', 'clientSecret'] }),
    ])
    await mountView()
    wrapper.getComponent(ActionMenu).vm.$emit('select', 'edit')
    await flushPromises()
    const secrets = [
      ...document.body.querySelectorAll<HTMLInputElement>('input[type="password"], textarea'),
    ]
    expect(secrets.map((field) => field.value)).toEqual(['', '', ''])
    expect(document.body.textContent).toContain('Laissez un secret vide')
  })

  it('propose de se reconnecter à un connecteur GitHub déjà configuré', async () => {
    mocks.api.connectors.mockResolvedValue([
      connector({ status: 'active', credentialsConfigured: ['accessToken', 'clientSecret'] }),
    ])
    mocks.api.authorizeGitHubConnector.mockResolvedValue({ url: '#github' })
    const assign = vi.fn()
    vi.stubGlobal('location', { ...window.location, assign })

    await mountView()
    const button = wrapper.findAll('button').find((item) => item.text() === 'Se reconnecter')
    expect(button).toBeDefined()
    await button!.trigger('click')
    await flushPromises()

    expect(mocks.api.authorizeGitHubConnector).toHaveBeenCalledWith('c1', '/apps/github/connecteur')
    expect(assign).toHaveBeenCalledWith('#github')
    vi.unstubAllGlobals()
  })

  it('confirme une reconnexion qui a gardé la configuration', async () => {
    mocks.query = { github: 'reconnected', githubValue: 'c1' }
    mocks.api.connectors.mockResolvedValue([connector({ status: 'active' })])
    await mountView()
    expect(wrapper.text()).toContain('installation, dépôts et listes liées sont conservés')
    expect(mocks.api.githubConnectorInstallations).not.toHaveBeenCalled()
  })
})
