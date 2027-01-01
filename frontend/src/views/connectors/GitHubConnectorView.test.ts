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

// The panels are teleported into the page: they go away with the view.
afterEach(() => wrapper.unmount())

describe('GitHubConnectorView', () => {
  it('only shows the GitHub connectors, as a section of the GitHub app', async () => {
    mocks.api.connectors.mockResolvedValue([
      connector(),
      connector({ id: 'c2', provider: 'autre', config: { appId: '99' } }),
    ])
    await mountView()
    // The page title (h1) is that of the app; the connector screen is one of its sections.
    expect(wrapper.find('h1').exists()).toBe(false)
    expect(wrapper.find('h2').text()).toBe('Connector')
    expect(wrapper.text()).toContain('Application 42')
    expect(wrapper.text()).not.toContain('Application 99')
    expect(wrapper.text()).toContain('To connect')
  })

  it('goes back to the GitHub app after the OAuth authorization', async () => {
    mocks.api.connectors.mockResolvedValue([connector()])
    mocks.api.authorizeGitHubConnector.mockRejectedValue(new Error('stop'))
    await mountView()
    await wrapper
      .findAll('button')
      .find((b) => b.text() === 'Connect GitHub')!
      .trigger('click')
    await flushPromises()
    expect(mocks.api.authorizeGitHubConnector).toHaveBeenCalledWith('c1', '/apps/github/connector')
  })

  it('offers to connect an installed App even after a reload of the page', async () => {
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
    expect(labels).toContain('Install on GitHub')
    expect(labels).toContain('Connect GitHub')
    expect(wrapper.text()).toContain('Once the App is installed on GitHub')
  })

  it('does not offer to connect an unfinished manifest', async () => {
    mocks.api.connectors.mockResolvedValue([
      connector({ config: { appId: '42', manifestPending: 'true' } }),
    ])
    await mountView()
    expect(wrapper.findAll('button').map((b) => b.text())).not.toContain('Connect GitHub')
  })

  it('explains an OAuth return error', async () => {
    mocks.query = { github: 'error', githubValue: 'oauth_exchange' }
    mocks.api.connectors.mockResolvedValue([connector()])
    await mountView()
    expect(wrapper.text()).toContain('GitHub refused to exchange the authorization code.')
  })

  it('explains that the manifest could not be saved without an encryption key', async () => {
    mocks.query = {
      github: 'manifest-error',
      githubValue: 'encryption',
      githubApp: 'girdra-projects-girdra-example',
    }
    mocks.api.connectors.mockResolvedValue([])
    await mountView()
    expect(wrapper.text()).toContain('no connector encryption key is configured')
    expect(wrapper.text()).toContain(
      'The App “girdra-projects-girdra-example” was created on GitHub',
    )
  })

  it('resumes the choice of the repositories after the OAuth return', async () => {
    mocks.query = { github: 'choose', githubValue: 'c1' }
    mocks.api.connectors.mockResolvedValue([connector({ credentialsConfigured: ['accessToken'] })])
    mocks.api.githubConnectorInstallations.mockResolvedValue([])
    await mountView()
    expect(mocks.api.githubConnectorInstallations).toHaveBeenCalledWith('c1')
    expect(document.body.textContent).toContain('Choose the installation and the repositories')
  })

  it('keeps the connected repositories checked when the selection is edited', async () => {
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
    mocks.api.githubConnectorRepositories.mockImplementation((_id: string, installation: number) =>
      Promise.resolve(
        installation === 7
          ? [
              { id: 1, nodeId: 'R1', fullName: 'acme/api', private: true },
              { id: 2, nodeId: 'R2', fullName: 'acme/new', private: false },
            ]
          : [{ id: 3, nodeId: 'R3', fullName: 'other/tools', private: false }],
      ),
    )
    mocks.api.configureGitHubConnector.mockResolvedValue(value)
    await mountView()
    await wrapper
      .findAll('button')
      .find((item) => item.text() === 'Choose the repositories')!
      .trigger('click')
    await flushPromises()
    // Every installation is read: the selection spans all of them.
    expect(mocks.api.githubConnectorRepositories).toHaveBeenCalledWith('c1', 6)
    expect(mocks.api.githubConnectorRepositories).toHaveBeenCalledWith('c1', 7)
    // A repository that became unreachable is announced before it is removed.
    expect(document.body.textContent).toMatch(
      /1 repository\s+will\s+no\s+longer\s+be\s+followed:\s+Acme\/gone/,
    )

    document.body.querySelector<HTMLElement>('[role="checkbox"][aria-label="acme/new"]')!.click()
    document.body.querySelector<HTMLElement>('[role="checkbox"][aria-label="other/tools"]')!.click()
    await flushPromises()
    document.body.querySelector<HTMLElement>('[role="dialog"] button[type="submit"]')!.click()
    await flushPromises()
    expect(mocks.api.configureGitHubConnector).toHaveBeenCalledWith('c1', {
      version: 1,
      installations: [
        { installationId: 6, repositories: ['other/tools'] },
        { installationId: 7, repositories: ['acme/api', 'acme/new'] },
      ],
    })
  })

  it('explains a first use and opens the configuration', async () => {
    mocks.api.connectors.mockResolvedValue([])
    await mountView()
    expect(wrapper.text()).toContain('No GitHub connector')
    await wrapper
      .findAll('button')
      .find((item) => item.text() === 'Set up GitHub')!
      .trigger('click')
    await flushPromises()
    expect(document.body.textContent).toContain('Create a GitHub App automatically')
  })

  it('never fills in the saved secrets when the application is edited', async () => {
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
    expect(document.body.textContent).toContain('Leave a secret empty')
  })

  it('offers to reconnect to a GitHub connector already configured', async () => {
    mocks.api.connectors.mockResolvedValue([
      connector({ status: 'active', credentialsConfigured: ['accessToken', 'clientSecret'] }),
    ])
    mocks.api.authorizeGitHubConnector.mockResolvedValue({ url: '#github' })
    const assign = vi.fn()
    vi.stubGlobal('location', { ...window.location, assign })

    await mountView()
    const button = wrapper.findAll('button').find((item) => item.text() === 'Reconnect')
    expect(button).toBeDefined()
    await button!.trigger('click')
    await flushPromises()

    expect(mocks.api.authorizeGitHubConnector).toHaveBeenCalledWith('c1', '/apps/github/connector')
    expect(assign).toHaveBeenCalledWith('#github')
    vi.unstubAllGlobals()
  })

  it('confirms a reconnection that kept the configuration', async () => {
    mocks.query = { github: 'reconnected', githubValue: 'c1' }
    mocks.api.connectors.mockResolvedValue([connector({ status: 'active' })])
    await mountView()
    expect(wrapper.text()).toContain('installation, repositories and linked lists are kept')
    expect(mocks.api.githubConnectorInstallations).not.toHaveBeenCalled()
  })
})
