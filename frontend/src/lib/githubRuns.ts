import type { GitHubActionRun, GitHubRunProgress } from '@/types/api'
import { t } from '@/i18n'
import { formatDate, formatRelative } from '@/i18n/format'

/** Labels and measures shared by the Actions summary of a list. */

export function runConclusionLabel(run: GitHubActionRun) {
  if (run.status !== 'completed')
    return run.status === 'queued' ? t('runs.state.queued') : t('runs.state.running')
  switch (run.conclusion) {
    case 'success':
      return t('runs.state.success')
    case 'failure':
      return t('runs.state.failure')
    case 'cancelled':
      return t('runs.state.cancelled')
    case 'skipped':
      return t('runs.state.skipped')
    case 'timed_out':
      return t('runs.state.timedOut')
    case 'action_required':
      return t('runs.state.actionRequired')
    default:
      return run.conclusion || t('common.done')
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
      return t('runs.event.push')
    case 'workflow_dispatch':
      return t('runs.event.manual')
    case 'schedule':
      return t('runs.event.schedule')
    case 'release':
      return t('runs.event.release')
    default:
      return event
  }
}

/**
 * Progress of a current run, from 0 to 1: finished steps, otherwise finished jobs while GitHub has
 * not detailed the steps yet. `null` when nothing can be measured.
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
  if (progress.totalJobs > 0)
    parts.push(t('runs.jobs', { done: progress.completedJobs, total: progress.totalJobs }))
  if (progress.totalSteps > 0)
    parts.push(t('runs.steps', { done: progress.completedSteps, total: progress.totalSteps }))
  return parts.join(' · ')
}

export function runDateLabel(value?: string) {
  if (!value) return t('runs.unknownDate')
  return formatDate(value, {
    weekday: 'short',
    day: 'numeric',
    month: 'short',
    hour: '2-digit',
    minute: '2-digit',
  })
}

/** “in 3 hours”, “12 min ago”: the largest unit that keeps a whole number. */
export function relativeLabel(value: string | undefined, now = Date.now()) {
  if (!value) return ''
  const seconds = Math.round((new Date(value).getTime() - now) / 1000)
  const units: [Intl.RelativeTimeFormatUnit, number][] = [
    ['day', 86400],
    ['hour', 3600],
    ['minute', 60],
  ]
  for (const [unit, size] of units) {
    if (Math.abs(seconds) >= size) return formatRelative(Math.round(seconds / size), unit)
  }
  return formatRelative(seconds, 'second')
}

/** Duration of a run: “4 min 12 s”, “1 h 03 min”. */
export function durationLabel(from?: string, to?: string | number) {
  if (!from || to === undefined) return ''
  const end = typeof to === 'number' ? to : new Date(to).getTime()
  const total = Math.max(0, Math.round((end - new Date(from).getTime()) / 1000))
  const hours = Math.floor(total / 3600)
  const minutes = Math.floor((total % 3600) / 60)
  const seconds = total % 60
  if (hours > 0)
    return t('runs.durationHours', { hours, minutes: String(minutes).padStart(2, '0') })
  if (minutes > 0)
    return t('runs.durationMinutes', { minutes, seconds: String(seconds).padStart(2, '0') })
  return t('runs.durationSeconds', { seconds })
}
