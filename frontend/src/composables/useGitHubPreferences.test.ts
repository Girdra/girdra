import { flushPromises } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const mocks = vi.hoisted(() => ({
  appPreferences: vi.fn(),
  updateAppPreferences: vi.fn(),
}))
vi.mock('@/lib/api', () => {
  class ApiError extends Error {
    constructor(
      message: string,
      readonly status: number,
    ) {
      super(message)
    }
  }
  return { ApiError, api: mocks }
})

const { ApiError } = await import('@/lib/api')
const { EMPTY_PULL_REQUEST_FILTERS, resetGitHubPreferencesForTest, useGitHubPreferences } =
  await import('./useGitHubPreferences')

const github = (overrides = {}) => ({
  pullRequestFilters: { ...EMPTY_PULL_REQUEST_FILTERS },
  pinnedWorkflows: [],
  ...overrides,
})

describe('useGitHubPreferences', () => {
  beforeEach(() => {
    resetGitHubPreferencesForTest()
    mocks.appPreferences.mockReset()
    mocks.updateAppPreferences.mockReset()
  })

  it('relit les filtres enregistrés et complète une préférence ancienne', async () => {
    mocks.appPreferences.mockResolvedValue({ version: 2, pinned: ['github'] })
    const preferences = useGitHubPreferences()
    await preferences.ready()
    expect(preferences.pullRequestFilters.value).toEqual(EMPTY_PULL_REQUEST_FILTERS)

    resetGitHubPreferencesForTest()
    mocks.appPreferences.mockResolvedValue({
      version: 3,
      pinned: [],
      github: github({ pullRequestFilters: { ...EMPTY_PULL_REQUEST_FILTERS, state: 'open' } }),
    })
    await preferences.ready()
    expect(preferences.pullRequestFilters.value.state).toBe('open')
  })

  it('enregistre les filtres sans renvoyer les apps épinglées', async () => {
    mocks.appPreferences.mockResolvedValue({ version: 4, pinned: ['github'], github: github() })
    const filters = { ...EMPTY_PULL_REQUEST_FILTERS, checks: 'failure' as const }
    mocks.updateAppPreferences.mockResolvedValue({
      version: 5,
      pinned: ['github'],
      github: github({ pullRequestFilters: filters }),
    })
    const preferences = useGitHubPreferences()
    await preferences.saveFilters(filters)
    expect(mocks.updateAppPreferences).toHaveBeenCalledWith({
      version: 4,
      github: github({ pullRequestFilters: filters }),
    })
    expect(preferences.pullRequestFilters.value.checks).toBe('failure')
  })

  it('épingle un workflow par liste et dépôt, et rejoue le changement après un conflit', async () => {
    mocks.appPreferences
      .mockResolvedValueOnce({ version: 1, pinned: [], github: github() })
      .mockResolvedValueOnce({
        version: 2,
        pinned: ['github'],
        github: github({
          pinnedWorkflows: [{ listId: 'other', repository: 'a/b', workflowId: 1 }],
        }),
      })
    mocks.updateAppPreferences
      .mockRejectedValueOnce(new ApiError('Conflit', 409))
      .mockImplementation(async (body) => ({ version: body.version + 1, pinned: [], ...body }))
    const preferences = useGitHubPreferences()
    await preferences.pinWorkflow('list-1', 'Acme/girdra', { id: 7, name: 'CI' })
    await flushPromises()

    expect(mocks.updateAppPreferences).toHaveBeenLastCalledWith({
      version: 2,
      github: github({
        pinnedWorkflows: [
          { listId: 'other', repository: 'a/b', workflowId: 1 },
          { listId: 'list-1', repository: 'Acme/girdra', workflowId: 7, workflowName: 'CI' },
        ],
      }),
    })
    expect(preferences.pinnedWorkflow('list-1', 'acme/girdra')?.workflowId).toBe(7)

    await preferences.pinWorkflow('list-1', 'acme/girdra')
    expect(preferences.pinnedWorkflow('list-1', 'Acme/girdra')).toBeUndefined()
    expect(preferences.pinnedWorkflow('other', 'a/b')?.workflowId).toBe(1)
  })
})
