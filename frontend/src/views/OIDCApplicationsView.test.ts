import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import OIDCApplicationsView from './OIDCApplicationsView.vue'
import { api, ApiError } from '@/lib/api'

vi.mock('@/lib/api', async (importOriginal) => {
  const original = await importOriginal<typeof import('@/lib/api')>()
  return {
    ...original,
    api: {
      ...original.api,
      listOIDCApplications: vi.fn(),
      createOIDCApplication: vi.fn(),
      updateOIDCApplication: vi.fn(),
      configureOIDCApplicationRoles: vi.fn(),
      configureOIDCCredentialGrantPolicy: vi.fn(),
      disableOIDCApplication: vi.fn(),
    },
  }
})

const application = {
  key: 'chores',
  clientId: 'app:chores',
  name: 'Chores',
  redirectUris: ['https://chores.example/cb'],
  applicationRoles: ['admin', 'worker'],
  roleMappings: { owner: 'admin', admin: 'admin', member: 'worker', reader: 'none' },
  version: 1,
  createdAt: '2026-12-10T00:00:00Z',
}
const mountView = () =>
  mount(OIDCApplicationsView, {
    global: { stubs: { RouterLink: { template: '<a><slot /></a>' } } },
  })

describe('Settings › Applications', () => {
  beforeEach(() => {
    vi.mocked(api.listOIDCApplications)
      .mockReset()
      .mockResolvedValue({ applications: [application] })
    vi.mocked(api.createOIDCApplication).mockReset().mockResolvedValue(application)
    vi.mocked(api.updateOIDCApplication).mockReset().mockResolvedValue(application)
    vi.mocked(api.configureOIDCApplicationRoles).mockReset().mockResolvedValue(application)
    vi.mocked(api.configureOIDCCredentialGrantPolicy).mockReset().mockResolvedValue(application)
    vi.mocked(api.disableOIDCApplication).mockReset().mockResolvedValue(undefined)
    vi.spyOn(window, 'confirm').mockReturnValue(true)
  })

  it('shows the isolated client and saves its exact URIs', async () => {
    const wrapper = mountView()
    await flushPromises()
    expect(wrapper.text()).toContain('app:chores')
    expect(wrapper.text()).toContain('MCP clients')
    await wrapper.get('input[pattern]').setValue('agenda')
    await wrapper.get('input[maxlength="120"]').setValue('Agenda')
    await wrapper.get('textarea').setValue('https://agenda.example/cb')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(api.createOIDCApplication).toHaveBeenCalledWith({
      key: 'agenda',
      name: 'Agenda',
      redirectUris: ['https://agenda.example/cb'],
    })
    expect(api.configureOIDCApplicationRoles).toHaveBeenCalledWith('chores', {
      applicationRoles: [],
      roleMappings: { owner: 'none', admin: 'none', member: 'none', reader: 'none' },
      version: 1,
    })
    expect(api.configureOIDCCredentialGrantPolicy).toHaveBeenCalledWith('chores', {
      maxTtlSeconds: 0,
      allowedRpIds: [],
      allowedClaims: [],
      allowedScopes: [],
      allowedActions: [],
      version: 1,
    })
  })

  it('edits with a version and disables after a confirmation', async () => {
    const wrapper = mountView()
    await flushPromises()
    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'Edit')
      ?.trigger('click')
    await wrapper.get('textarea').setValue('https://chores.example/new')
    await wrapper.get('input[type="number"]').setValue('1800')
    const textareas = wrapper.findAll('textarea')
    await textareas[2]!.setValue('chores.example')
    await textareas[3]!.setValue('roles\napps')
    await textareas[4]!.setValue('openid\napps')
    await textareas[5]!.setValue('credential.bind')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(api.updateOIDCApplication).toHaveBeenCalledWith('chores', {
      name: 'Chores',
      redirectUris: ['https://chores.example/new'],
      version: 1,
    })
    expect(api.configureOIDCApplicationRoles).toHaveBeenCalledWith('chores', {
      applicationRoles: ['admin', 'worker'],
      roleMappings: { owner: 'admin', admin: 'admin', member: 'worker', reader: 'none' },
      version: 1,
    })
    expect(api.configureOIDCCredentialGrantPolicy).toHaveBeenCalledWith('chores', {
      maxTtlSeconds: 1800,
      allowedRpIds: ['chores.example'],
      allowedClaims: ['roles', 'apps'],
      allowedScopes: ['openid', 'apps'],
      allowedActions: ['credential.bind'],
      version: 1,
    })
    const disable = wrapper.findAll('button').find((button) => button.text() === 'Turn off')
    await disable?.trigger('click')
    await flushPromises()
    expect(api.disableOIDCApplication).toHaveBeenCalledWith('chores', 1)
  })

  it('keeps the form and reloads after a version conflict', async () => {
    vi.mocked(api.updateOIDCApplication).mockRejectedValue(new ApiError('Conflict', 409))
    const wrapper = mountView()
    await flushPromises()
    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'Edit')
      ?.trigger('click')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(wrapper.text()).toContain('Conflict')
    expect(api.listOIDCApplications).toHaveBeenCalledTimes(2)
    expect(wrapper.get('input[pattern]').element.getAttribute('disabled')).not.toBeNull()
  })

  it('fills in the settings and waits for an explicit confirmation of the owner', async () => {
    const wrapper = mountView()
    await flushPromises()
    await wrapper
      .get('input[type="url"]')
      .setValue(
        'https://girdra.example/oauth/oidc/authorize?client_id=app%3Aagenda&client_name=Agenda&redirect_uri=https%3A%2F%2Fagenda.example%2Fcb&response_type=code&scope=openid%20profile&code_challenge_method=S256&code_challenge=ephemeral&state=secret',
      )
    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'Analyze and fill in')
      ?.trigger('click')
    await flushPromises()

    expect((wrapper.get('input[pattern]').element as HTMLInputElement).value).toBe('agenda')
    expect((wrapper.get('input[maxlength="120"]').element as HTMLInputElement).value).toBe('Agenda')
    expect(wrapper.get('textarea').element.value).toBe('https://agenda.example/cb')
    expect(wrapper.text()).toContain('app:agenda')
    expect(wrapper.text()).toContain('openid, profile')
    expect(wrapper.text()).not.toContain('secret')
    expect(api.createOIDCApplication).not.toHaveBeenCalled()

    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'Cancel the import')
      ?.trigger('click')
    expect(api.createOIDCApplication).not.toHaveBeenCalled()
    await wrapper.get('input[pattern]').setValue('agenda')
    await wrapper.get('input[maxlength="120"]').setValue('Agenda')
    await wrapper.get('textarea').setValue('https://agenda.example/cb')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(api.createOIDCApplication).toHaveBeenCalledWith({
      key: 'agenda',
      name: 'Agenda',
      redirectUris: ['https://agenda.example/cb'],
    })
  })

  it('does not change an existing application when its key is imported', async () => {
    const wrapper = mountView()
    await flushPromises()
    await wrapper
      .get('input[type="url"]')
      .setValue(
        'https://girdra.example/oauth/oidc/authorize?client_id=app%3Achores&redirect_uri=https%3A%2F%2Fchores.example%2Fcb&response_type=code&scope=openid&code_challenge_method=S256&code_challenge=ephemeral',
      )
    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'Analyze and fill in')
      ?.trigger('click')
    await flushPromises()

    expect(wrapper.text()).toContain('The key “chores” has already been used')
    expect(api.createOIDCApplication).not.toHaveBeenCalled()
    expect(api.updateOIDCApplication).not.toHaveBeenCalled()
  })
})
