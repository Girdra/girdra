import { api } from '@/lib/api'
import type { GitHubSyncRun } from '@/types/api'
import { t } from '@/i18n'

const POLL_INTERVAL_MS = 2000
const MAX_WAIT_MS = 35 * 60 * 1000

const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms))

/**
 * Follows a GitHub sync started in the background until it ends. The server cannot answer within
 * the time limit of a request: starting it returns right away and the progress is read from the
 * status of the connector.
 */
export async function waitGitHubSync(
  connectorId: string,
  started: GitHubSyncRun,
  options: { interval?: number; onProgress?: (run: GitHubSyncRun) => void } = {},
): Promise<GitHubSyncRun> {
  let run = started
  const deadline = Date.now() + MAX_WAIT_MS
  while (run.status === 'running' && Date.now() < deadline) {
    await sleep(options.interval ?? POLL_INTERVAL_MS)
    run = await api.githubSyncStatus(connectorId)
    options.onProgress?.(run)
  }
  return run
}

/** Readable summary of a finished sync. */
export function describeGitHubSync(run: GitHubSyncRun): string {
  if (run.status === 'running') return t('githubSync.running')
  const parts = []
  if (run.kind !== 'issues') parts.push(t('githubSync.pullRequests', { count: run.pullRequests }))
  parts.push(
    t('githubSync.created', { count: run.issuesCreated }),
    t('githubSync.updated', { count: run.issuesUpdated }),
    t('githubSync.unchanged', { count: run.issuesSkipped }),
  )
  if (run.actionRuns) parts.push(t('githubSync.actionRuns', { count: run.actionRuns }))
  const summary = parts.join(', ') + '.'
  if (run.errors.length === 0) return summary
  const details = run.errors
    .slice(0, 3)
    .map((error) => (error.repository ? `${error.repository} · ` : '') + error.message)
    .join('; ')
  return `${summary} ${t('githubSync.errors', { count: run.errors.length, details })}`
}
