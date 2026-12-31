import type { GitHubActionRun, GitHubRunProgress } from '@/types/api'

/** Libellés et mesures partagés par le résumé des Actions d'une liste. */

export function runConclusionLabel(run: GitHubActionRun) {
  if (run.status !== 'completed') return run.status === 'queued' ? 'En attente' : 'En cours'
  switch (run.conclusion) {
    case 'success':
      return 'Réussi'
    case 'failure':
      return 'Échec'
    case 'cancelled':
      return 'Annulé'
    case 'skipped':
      return 'Ignoré'
    case 'timed_out':
      return 'Délai dépassé'
    case 'action_required':
      return 'Action requise'
    default:
      return run.conclusion || 'Terminé'
  }
}

export type RunTone = 'success' | 'danger' | 'neutral'

export function runTone(run: GitHubActionRun): RunTone {
  if (run.conclusion === 'success') return 'success'
  if (run.conclusion === 'failure' || run.conclusion === 'timed_out') return 'danger'
  return 'neutral'
}

export function runEventLabel(event: string) {
  switch (event) {
    case 'pull_request':
      return 'Pull request'
    case 'push':
      return 'Envoi de commits'
    case 'workflow_dispatch':
      return 'Lancement manuel'
    case 'schedule':
      return 'Planification'
    case 'release':
      return 'Publication'
    default:
      return event
  }
}

/**
 * Avancement d'un run en cours, de 0 à 1 : étapes terminées, sinon jobs terminés tant que GitHub
 * n'a pas encore détaillé les étapes. `null` quand rien n'est mesurable.
 */
export function runProgressRatio(progress?: GitHubRunProgress): number | null {
  if (!progress) return null
  if (progress.totalSteps > 0) return progress.completedSteps / progress.totalSteps
  if (progress.totalJobs > 0) return progress.completedJobs / progress.totalJobs
  return null
}

export function runProgressLabel(progress?: GitHubRunProgress) {
  if (!progress) return ''
  const parts: string[] = []
  if (progress.totalJobs > 0) parts.push(`${progress.completedJobs}/${progress.totalJobs} jobs`)
  if (progress.totalSteps > 0)
    parts.push(`${progress.completedSteps}/${progress.totalSteps} étapes`)
  return parts.join(' · ')
}

const dateFormat = new Intl.DateTimeFormat('fr-FR', {
  weekday: 'short',
  day: 'numeric',
  month: 'short',
  hour: '2-digit',
  minute: '2-digit',
})
const relativeFormat = new Intl.RelativeTimeFormat('fr-FR', { numeric: 'auto' })

export function runDateLabel(value?: string) {
  if (!value) return 'Date inconnue'
  return dateFormat.format(new Date(value))
}

/** « dans 3 h », « il y a 12 min » : l'unité la plus grande qui garde un nombre entier. */
export function relativeLabel(value: string | undefined, now = Date.now()) {
  if (!value) return ''
  const seconds = Math.round((new Date(value).getTime() - now) / 1000)
  const units: [Intl.RelativeTimeFormatUnit, number][] = [
    ['day', 86400],
    ['hour', 3600],
    ['minute', 60],
  ]
  for (const [unit, size] of units) {
    if (Math.abs(seconds) >= size) return relativeFormat.format(Math.round(seconds / size), unit)
  }
  return relativeFormat.format(seconds, 'second')
}

/** Durée d'un run : « 4 min 12 s », « 1 h 03 min ». */
export function durationLabel(from?: string, to?: string | number) {
  if (!from || to === undefined) return ''
  const end = typeof to === 'number' ? to : new Date(to).getTime()
  const total = Math.max(0, Math.round((end - new Date(from).getTime()) / 1000))
  const hours = Math.floor(total / 3600)
  const minutes = Math.floor((total % 3600) / 60)
  const seconds = total % 60
  if (hours > 0) return `${hours} h ${String(minutes).padStart(2, '0')} min`
  if (minutes > 0) return `${minutes} min ${String(seconds).padStart(2, '0')} s`
  return `${seconds} s`
}
