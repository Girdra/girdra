import { api } from '@/lib/api'
import type { GitHubSyncRun } from '@/types/api'

const POLL_INTERVAL_MS = 2000
const MAX_WAIT_MS = 35 * 60 * 1000

const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms))

/**
 * Suit une synchronisation GitHub lancée en arrière-plan jusqu'à sa fin. Le serveur ne
 * peut pas répondre dans le délai d'une requête : le lancement rend la main tout de
 * suite et l'avancement se lit sur le statut du connecteur.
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

/** Résumé lisible d'une synchronisation terminée. */
export function describeGitHubSync(run: GitHubSyncRun): string {
  if (run.status === 'running') return 'Synchronisation toujours en cours sur le serveur.'
  const parts = []
  if (run.kind !== 'issues') parts.push(`${run.pullRequests} Pull Request(s) synchronisée(s)`)
  parts.push(
    `${run.issuesCreated} carte(s) créée(s)`,
    `${run.issuesUpdated} mise(s) à jour`,
    `${run.issuesSkipped} inchangée(s)`,
  )
  if (run.actionRuns) parts.push(`${run.actionRuns} exécution(s) GitHub Actions relue(s)`)
  const summary = parts.join(', ') + '.'
  if (run.errors.length === 0) return summary
  return `${summary} ${run.errors.length} erreur(s) : ${run.errors
    .slice(0, 3)
    .map((error) => (error.repository ? `${error.repository} · ` : '') + error.message)
    .join(' ; ')}`
}
