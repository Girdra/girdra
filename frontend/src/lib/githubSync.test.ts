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
  it('suit le statut du serveur jusqu’à la fin de la synchronisation', async () => {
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

  it('ne relit pas le statut d’une synchronisation déjà terminée', async () => {
    mocks.githubSyncStatus.mockClear()

    await waitGitHubSync('c1', run({ status: 'failed' }), { interval: 0 })

    expect(mocks.githubSyncStatus).not.toHaveBeenCalled()
  })
})

describe('describeGitHubSync', () => {
  it('résume les compteurs et les premières erreurs', () => {
    const text = describeGitHubSync(
      run({
        status: 'partial',
        pullRequests: 182,
        issuesCreated: 3,
        errors: [{ repository: 'acme/girdra', message: 'Issues GitHub inaccessibles' }],
      }),
    )

    expect(text).toContain('182 Pull Request(s)')
    expect(text).toContain('3 carte(s) créée(s)')
    expect(text).toContain('acme/girdra · Issues GitHub inaccessibles')
  })

  it('ne parle pas de Pull Requests pour une synchronisation des Issues', () => {
    expect(describeGitHubSync(run({ kind: 'issues', status: 'succeeded' }))).not.toContain(
      'Pull Request',
    )
  })
})
