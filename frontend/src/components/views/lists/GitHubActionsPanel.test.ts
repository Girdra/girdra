import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const mocks = vi.hoisted(() => ({
  connectors: vi.fn(),
  githubActionsOverview: vi.fn(),
  appPreferences: vi.fn(),
  updateAppPreferences: vi.fn(),
}))
vi.mock('@/lib/api', () => ({ api: mocks, ApiError: class extends Error {} }))
vi.mock('@/composables/useLiveUpdates', () => ({ useLiveRefresh: vi.fn() }))

const GitHubActionsPanel = (await import('./GitHubActionsPanel.vue')).default
const SelectField = (await import('@/components/ds/SelectField.vue')).default
const { resetGitHubPreferencesForTest } = await import('@/composables/useGitHubPreferences')

const run = (overrides = {}) => ({
  id: 42,
  workflowId: 1,
  repository: 'acme/girdra',
  name: 'CI',
  runNumber: 42,
  attempt: 1,
  event: 'push',
  branch: 'main',
  status: 'completed',
  conclusion: 'success',
  url: 'https://github.com/Acme/girdra/actions/runs/42',
  actor: 'Acme',
  createdAt: '2026-11-20T10:00:00Z',
  updatedAt: '2026-11-20T10:02:00Z',
  startedAt: '2026-11-20T10:00:00Z',
  headSha: 'abcdef123456',
  ...overrides,
})

const workflows = [
  { id: 1, name: 'CI', state: 'active' },
  { id: 2, name: 'Coverage', state: 'active' },
]

describe('GitHubActionsPanel', () => {
  beforeEach(() => {
    resetGitHubPreferencesForTest()
    mocks.connectors.mockReset().mockResolvedValue([
      {
        id: 'connector-1',
        provider: 'github',
        status: 'active',
        config: {
          repositories: 'Acme/girdra, Acme/another',
          repositoryListMappings: JSON.stringify({
            'Acme/girdra': 'list-1',
            'Acme/another': 'list-2',
          }),
        },
      },
    ])
    mocks.appPreferences.mockReset().mockResolvedValue({ version: 1, pinned: [] })
    mocks.updateAppPreferences.mockReset()
    mocks.githubActionsOverview.mockReset()
  })
  afterEach(() => vi.useRealTimers())

  it('shows the current run with its progress and the last run of the linked repository', async () => {
    mocks.githubActionsOverview.mockResolvedValue({
      repository: 'acme/girdra',
      source: 'local',
      workflows,
      current: run({ id: 43, runNumber: 43, status: 'in_progress', conclusion: undefined }),
      progress: {
        completedJobs: 1,
        totalJobs: 2,
        completedSteps: 3,
        totalSteps: 4,
        currentJob: 'test',
        currentStep: 'go test',
      },
      latest: run(),
    })
    const wrapper = mount(GitHubActionsPanel, { props: { listId: 'list-1' } })
    await flushPromises()

    expect(mocks.githubActionsOverview).toHaveBeenCalledTimes(1)
    expect(mocks.githubActionsOverview).toHaveBeenCalledWith(
      'connector-1',
      'Acme/girdra',
      'list-1',
      undefined,
    )
    const progress = wrapper.get('[role="progressbar"]')
    expect(progress.attributes('aria-valuenow')).toBe('75')
    expect(wrapper.text()).toContain('CI #43')
    expect(wrapper.text()).toContain('1/2 jobs · 3/4 steps · test: go test')
    expect(wrapper.get('section[aria-label="Latest run"]').text()).toContain('CI #42')
    expect(wrapper.get('section[aria-label="Latest run"]').text()).toContain('Succeeded')
    expect(wrapper.find('select').exists()).toBe(false)
    wrapper.unmount()
  })

  it('announces the next scheduled run when nothing is running', async () => {
    mocks.githubActionsOverview.mockResolvedValue({
      repository: 'acme/girdra',
      source: 'local',
      workflows,
      next: { at: '2099-01-01T03:00:00Z', workflowName: 'Coverage', estimated: false },
      latest: run({ conclusion: 'failure' }),
    })
    const wrapper = mount(GitHubActionsPanel, { props: { listId: 'list-1' } })
    await flushPromises()

    const next = wrapper.get('section[aria-label="Next run"]').text()
    expect(next).toContain('Coverage')
    expect(next).toMatch(/(Dec 31|Jan 1)/)
    expect(wrapper.find('[role="progressbar"]').exists()).toBe(false)
    expect(wrapper.get('section[aria-label="Latest run"]').text()).toContain('Failed')
    wrapper.unmount()
  })

  it('opens the linked repository without passing the click to the control bar', async () => {
    mocks.githubActionsOverview.mockResolvedValue({
      repository: 'acme/girdra',
      source: 'local',
      workflows,
    })
    const wrapper = mount(GitHubActionsPanel, { props: { listId: 'list-1' } })
    await flushPromises()
    let parentClicks = 0
    wrapper.element.addEventListener('click', () => parentClicks++)

    const repositoryLink = wrapper.get('a[aria-label="Open the GitHub repository Acme/girdra"]')
    expect(repositoryLink.attributes('href')).toBe('https://github.com/Acme/girdra')
    expect(repositoryLink.attributes('target')).toBe('_blank')
    expect(repositoryLink.attributes('rel')).toBe('noopener noreferrer')
    await repositoryLink.trigger('click')
    expect(parentClicks).toBe(0)
    wrapper.unmount()
  })

  it('keeps the run readable in the compact format of the control bar', async () => {
    mocks.githubActionsOverview.mockResolvedValue({
      repository: 'acme/girdra',
      source: 'local',
      workflows,
      current: run({ status: 'in_progress', conclusion: undefined }),
      progress: {
        completedJobs: 1,
        totalJobs: 2,
        completedSteps: 3,
        totalSteps: 4,
      },
      latest: run({ name: 'History that must not take up space' }),
    })
    const wrapper = mount(GitHubActionsPanel, { props: { listId: 'list-1', compact: true } })
    await flushPromises()

    expect(wrapper.get('[aria-label="GitHub Actions"]').text()).toContain('CI #42')
    expect(wrapper.find('[role="progressbar"]').exists()).toBe(false)
    expect(wrapper.find('section[aria-label="Latest run"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('only shows the next run, without history, when no run is in progress in compact format', async () => {
    mocks.githubActionsOverview.mockResolvedValue({
      repository: 'acme/girdra',
      source: 'local',
      workflows,
      next: { at: '2099-01-01T03:00:00Z', workflowName: 'Coverage', estimated: false },
      latest: run({ name: 'History that must not take up space' }),
    })
    const wrapper = mount(GitHubActionsPanel, { props: { listId: 'list-1', compact: true } })
    await flushPromises()

    expect(wrapper.get('section[aria-label="Next run"]').text()).toContain('Coverage')
    expect(wrapper.find('section[aria-label="Current run"]').exists()).toBe(false)
    expect(wrapper.find('section[aria-label="Latest run"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('pins the chosen workflow to the list for good', async () => {
    mocks.githubActionsOverview.mockResolvedValue({
      repository: 'acme/girdra',
      source: 'local',
      workflows,
    })
    mocks.updateAppPreferences.mockImplementation(async (body) => ({ ...body, version: 2 }))
    const wrapper = mount(GitHubActionsPanel, { props: { listId: 'list-1' } })
    await flushPromises()

    wrapper.getComponent(SelectField).vm.$emit('update:modelValue', '2')
    await flushPromises()

    expect(mocks.updateAppPreferences).toHaveBeenCalledWith({
      version: 1,
      github: expect.objectContaining({
        pinnedWorkflows: [
          {
            listId: 'list-1',
            repository: 'Acme/girdra',
            workflowId: 2,
            workflowName: 'Coverage',
          },
        ],
      }),
    })
    expect(mocks.githubActionsOverview).toHaveBeenLastCalledWith(
      'connector-1',
      'Acme/girdra',
      'list-1',
      2,
    )
    expect(wrapper.text()).toContain('No current or scheduled runs.')
    wrapper.unmount()
  })
})
