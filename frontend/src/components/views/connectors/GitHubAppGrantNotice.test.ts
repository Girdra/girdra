import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { api } from '@/lib/api'
import GitHubAppGrantNotice from './GitHubAppGrantNotice.vue'

describe('GitHubAppGrantNotice', () => {
  afterEach(() => vi.restoreAllMocks())

  it('lists what to add on the App then what to accept on the installation', async () => {
    vi.spyOn(api, 'githubAppGrant').mockResolvedValue({
      checkable: true,
      upToDate: false,
      manifestVersion: '3',
      appPermissions: [],
      appEvents: ['issues', 'push', 'workflow_job'],
      installationPermissions: [{ name: 'contents', required: 'read' }],
      installationEvents: [],
      appSettingsUrl: 'https://github.com/settings/apps/girdra/permissions',
      installationSettingsUrl: 'https://github.com/settings/installations/42',
    })

    const wrapper = mount(GitHubAppGrantNotice, { props: { connectorId: 'c1' } })
    await flushPromises()

    expect(wrapper.text()).toContain('Events: Issues, Push, Workflow job')
    expect(wrapper.text()).toContain('Contents: read only')
    const links = wrapper.findAll('a').map((link) => link.attributes('href'))
    expect(links).toEqual([
      'https://github.com/settings/apps/girdra/permissions',
      'https://github.com/settings/installations/42',
    ])
  })

  it('shows an App that is up to date', async () => {
    vi.spyOn(api, 'githubAppGrant').mockResolvedValue({
      checkable: true,
      upToDate: true,
      manifestVersion: '3',
      appPermissions: [],
      appEvents: [],
      installationPermissions: [],
      installationEvents: [],
    })

    const wrapper = mount(GitHubAppGrantNotice, { props: { connectorId: 'c1' } })
    await flushPromises()

    expect(wrapper.text()).toContain('matches the Girdra manifest v3')
  })
})
