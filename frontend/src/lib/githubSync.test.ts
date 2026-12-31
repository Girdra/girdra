import { describe, expect, it, vi } from 'vitest'
import type { GitHubSyncRun } from '@/types/api'

const mocks = vi.hoisted(() => ({ githubSyncStatus: vi.fn() }))
vi.mock('@/lib/api', () => ({ api: mocks }))
const { describeGitHubSync, waitGitHubSync } = await import('./githubSync')

const run = (extra: Partial<GitHubSyncRun> = {}): GitHubSyncRun => ({
  kind: 'reconcile',
  status: 'running',
  issuesCreated: 0,
  issuesUpdated: 0,
  issuesSkipped: 0,
  pullRequests: 0,
  pullRequestsSkipped: 0,
  errors: [],
  ...extra,
})

describe('waitGitHubSync', () => {
  it('follows the status of the server until the end of the synchronization', async () => {
    mocks.githubSyncStatus
      .mockResolvedValueOnce(run({ pullRequests: 40 }))
      .mockResolvedValueOnce(run({ status: 'succeeded', pullRequests: 182 }))
    const progress = vi.fn()

    const finished = await waitGitHubSync('c1', run(), { interval: 0, onProgress: progress })

    expect(finished.status).toBe('succeeded')
    expect(finished.pullRequests).toBe(182)
    expect(mocks.githubSyncStatus).toHaveBeenCalledWith('c1')
    expect(progress).toHaveBeenCalledTimes(2)
  })

  it('does not read the status of a finished synchronization again', async () => {
    mocks.githubSyncStatus.mockClear()

    await waitGitHubSync('c1', run({ status: 'failed' }), { interval: 0 })

    expect(mocks.githubSyncStatus).not.toHaveBeenCalled()
  })
})

describe('describeGitHubSync', () => {
  it('sums up the counters and the first errors', () => {
    const text = describeGitHubSync(
      run({
        status: 'partial',
        pullRequests: 182,
        issuesCreated: 3,
        errors: [{ repository: 'acme/girdra', message: 'Issues GitHub inaccessibles' }],
      }),
    )

    expect(text).toContain('182 pull requests synchronized')
    expect(text).toContain('3 items created')
    expect(text).toContain('acme/girdra · Issues GitHub inaccessibles')
  })

  it('does not mention Pull Requests for a synchronization of Issues', () => {
    expect(describeGitHubSync(run({ kind: 'issues', status: 'succeeded' }))).not.toContain(
      'Pull request',
    )
  })
})
