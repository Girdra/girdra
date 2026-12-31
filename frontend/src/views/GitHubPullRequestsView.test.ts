import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'

const mocks = vi.hoisted(() => ({
  connectors: vi.fn(),
  githubPullRequests: vi.fn(),
  githubSyncStatus: vi.fn(),
  reconcileGitHub: vi.fn(),
  appPreferences: vi.fn(),
  updateAppPreferences: vi.fn(),
}))
vi.mock('@/lib/api', () => ({ api: mocks, ApiError: class extends Error {} }))
vi.mock('@/composables/useWorkspace', () => ({
  useWorkspace: () => ({
    load: vi.fn().mockResolvedValue(undefined),
    spaces: ref([
      { id: 'maison', name: 'Maison' },
      { id: 'projets', name: 'Projets' },
    ]),
  }),
}))
vi.mock('@/composables/useLiveUpdates', () => ({ useLiveRefresh: vi.fn() }))
vi.mock('vue-router', () => ({ RouterLink: { template: '<a><slot /></a>' } }))

const View = (await import('./GitHubPullRequestsView.vue')).default
const SelectField = (await import('@/components/ds/SelectField.vue')).default
const { EMPTY_PULL_REQUEST_FILTERS, resetGitHubPreferencesForTest } =
  await import('@/composables/useGitHubPreferences')

beforeEach(() => {
  resetGitHubPreferencesForTest()
  mocks.appPreferences.mockReset().mockResolvedValue({ version: 1, pinned: [] })
  mocks.updateAppPreferences.mockReset()
})

const pull = (id: string, repository: string, updatedAt: string) => ({
  id,
  repository,
  number: Number(id),
  title: `PR ${id}`,
  url: '#',
  state: 'open',
  draft: false,
  merged: false,
  author: 'Acme',
  baseRef: 'main',
  headRef: 'feature',
  reviewState: 'pending',
  checksState: 'pending',
  updatedAt,
  issueLinks:
    id === '2'
      ? [
          {
            id: 'issue-link-7',
            itemId: 'girdra-item-7',
            issueNumber: 7,
            title: 'Bug fermé',
            url: 'https://github.com/Acme/girdra/issues/7',
            state: 'closed',
          },
        ]
      : [],
})

describe('GitHubPullRequestsView', () => {
  it('affiche les Pull Requests de tous les espaces et seulement les erreurs récentes', async () => {
    mocks.connectors.mockResolvedValue([{ id: 'c1', provider: 'github' }])
    mocks.githubSyncStatus.mockResolvedValue({ status: 'idle', errors: [] })
    mocks.githubPullRequests.mockImplementation(async (workspaceId: string) =>
      workspaceId === 'projets'
        ? [pull('2', 'acme/girdra', '2026-11-21T10:00:00Z')]
        : [pull('1', 'acme/brain', '2026-11-20T10:00:00Z')],
    )

    const wrapper = mount(View)
    await flushPromises()

    expect(mocks.githubPullRequests).toHaveBeenCalledWith('maison', expect.any(Object))
    expect(mocks.githubPullRequests).toHaveBeenCalledWith('projets', expect.any(Object))
    const text = wrapper.text()
    expect(text.indexOf('acme/girdra #2')).toBeGreaterThan(-1)
    expect(text.indexOf('acme/girdra #2')).toBeLessThan(text.indexOf('acme/brain #1'))
    expect(text).toContain('Issue fermée')
    expect(text).not.toContain('Issue closed')
  })

  it('lance la synchronisation en arrière-plan puis affiche son résultat', async () => {
    vi.useFakeTimers()
    mocks.githubPullRequests.mockResolvedValue([])
    mocks.reconcileGitHub.mockResolvedValue({
      kind: 'reconcile',
      status: 'running',
      issuesCreated: 0,
      issuesUpdated: 0,
      issuesSkipped: 0,
      pullRequests: 0,
      pullRequestsSkipped: 0,
      errors: [],
    })

    const wrapper = mount(View)
    await vi.runAllTimersAsync()
    mocks.githubSyncStatus.mockResolvedValue({
      kind: 'reconcile',
      status: 'succeeded',
      issuesCreated: 4,
      issuesUpdated: 0,
      issuesSkipped: 0,
      pullRequests: 182,
      pullRequestsSkipped: 0,
      errors: [],
    })

    await wrapper.get('button').trigger('click')
    expect(wrapper.text()).toContain('Synchronisation lancée')
    await vi.runAllTimersAsync()

    expect(mocks.reconcileGitHub).toHaveBeenCalledWith('c1', undefined)
    expect(wrapper.text()).toContain('182 Pull Request(s) synchronisée(s)')
    vi.useRealTimers()
  })

  it('restaure les filtres mémorisés et enregistre chaque changement', async () => {
    mocks.connectors.mockResolvedValue([{ id: 'c1', provider: 'github' }])
    mocks.githubSyncStatus.mockResolvedValue({ status: 'idle', errors: [] })
    mocks.githubPullRequests.mockReset().mockResolvedValue([])
    mocks.appPreferences.mockResolvedValue({
      version: 3,
      pinned: ['github'],
      github: {
        pullRequestFilters: {
          ...EMPTY_PULL_REQUEST_FILTERS,
          workspaceId: 'projets',
          repository: 'acme/girdra',
          state: 'open',
        },
        pinnedWorkflows: [],
      },
    })
    mocks.updateAppPreferences.mockImplementation(async (body) => ({ ...body, version: 4 }))

    const wrapper = mount(View)
    await flushPromises()

    expect(mocks.githubPullRequests).toHaveBeenCalledTimes(1)
    expect(mocks.githubPullRequests).toHaveBeenCalledWith(
      'projets',
      expect.objectContaining({ repository: 'acme/girdra', state: 'open' }),
    )
    expect(wrapper.find('select').exists()).toBe(false)
    expect(wrapper.find('input[type="checkbox"]').exists()).toBe(false)
    const checks = wrapper
      .findAllComponents(SelectField)
      .find((field) => field.props('ariaLabel') === 'Checks')!
    checks.vm.$emit('update:modelValue', 'failure')
    await flushPromises()

    expect(mocks.updateAppPreferences).toHaveBeenCalledWith({
      version: 3,
      github: {
        pullRequestFilters: {
          ...EMPTY_PULL_REQUEST_FILTERS,
          workspaceId: 'projets',
          repository: 'acme/girdra',
          state: 'open',
          checks: 'failure',
        },
        pinnedWorkflows: [],
      },
    })
    expect(mocks.githubPullRequests).toHaveBeenLastCalledWith(
      'projets',
      expect.objectContaining({ checks: 'failure' }),
    )

    await wrapper
      .findAll('button')
      .find((button) => button.text() === 'Réinitialiser les filtres')!
      .trigger('click')
    await flushPromises()
    expect(mocks.githubPullRequests).toHaveBeenCalledWith('maison', expect.any(Object))
    wrapper.unmount()
  })
})
