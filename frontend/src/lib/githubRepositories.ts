import type {
  GitHubListChoice,
  GitHubListMapping,
  GitHubSyncRun,
  GitHubWorkflowOption,
  GitHubWorkflowStatusRule,
} from '@/types/api'
import type { StatusKind } from '@/lib/statusKind'
import type { Tone } from '@/lib/tones'
import { t } from '@/i18n'
import { serverMessage } from '@/lib/api/messages'
import { compareText, formatChoice, formatList } from '@/i18n/format'

/** State of a repository linked to Girdra, from the most to the least worrying. */
export type RepositoryHealth = 'error' | 'quiet' | 'unlinked' | 'ok'

export const HEALTH_DISPLAY: Record<
  RepositoryHealth,
  { label: string; filter: string; kind: StatusKind; tone: Tone }
> = {
  error: {
    label: t('githubRepositories.health.error'),
    filter: t('githubRepositories.health.error'),
    kind: 'blocked',
    tone: 'red',
  },
  quiet: {
    label: t('githubRepositories.health.quiet'),
    filter: t('githubRepositories.health.quiet'),
    kind: 'review',
    tone: 'amber',
  },
  unlinked: {
    label: t('githubRepositories.health.unlinked'),
    filter: t('githubRepositories.health.unlinked'),
    kind: 'later',
    tone: 'slate',
  },
  ok: {
    label: t('statuses.group.active'),
    filter: t('githubRepositories.health.ok'),
    kind: 'done',
    tone: 'green',
  },
}

/** The repositories to look at first, then those that work, then those that do nothing. */
const HEALTH_ORDER: RepositoryHealth[] = ['error', 'quiet', 'ok', 'unlinked']

/** Beyond this, a linked repository that no longer receives anything deserves a check. */
export const QUIET_AFTER_DAYS = 30

export type Automation = {
  kind: 'issue-open' | 'issue-closed' | 'pull-request' | 'workflow'
  text: string
  paused?: boolean
}

export type RepositoryRow = {
  mapping: GitHubListMapping
  health: RepositoryHealth
  /** What is wrong, ready to read; empty for a healthy repository or one without a list. */
  problems: string[]
  automations: Automation[]
}

const quote = (text: string) => t('common.quoted', { text })

const statusName = (list: GitHubListChoice, id: string | undefined) => {
  const status = list.statuses.find((entry) => entry.id === id)
  return status ? quote(status.name) : t('githubRepositories.deletedStatus')
}

/** Rule triggered by the merge of a pull request, in one sentence. */
function describeMergeRule(rule: GitHubWorkflowStatusRule, list: GitHubListChoice): string {
  const known = list.statuses.filter((status) => rule.sourceStatusIds.includes(status.id))
  const sources = known.map((status) => quote(status.name))
  if (sources.length < rule.sourceStatusIds.length)
    sources.push(t('githubRepositories.deletedStatus'))
  const from = sources.length ? formatChoice(sources) : t('githubRepositories.statusToChoose')
  const target = rule.targetStatusId
    ? statusName(list, rule.targetStatusId)
    : t('githubRepositories.statusToChoose')
  const branch = rule.branch?.trim()
  return branch
    ? t('githubRepositories.rule.mergeOnBranch', { branch: quote(branch), sources: from, target })
    : t('githubRepositories.rule.merge', { sources: from, target })
}

/** GitHub Actions rule in one sentence; an absent or deleted choice stays visible. */
export function describeWorkflowRule(
  rule: GitHubWorkflowStatusRule,
  list: GitHubListChoice,
  workflows: readonly GitHubWorkflowOption[],
): string {
  if (rule.onMerge) return describeMergeRule(rule, list)
  const names = (rule.workflowIds ?? []).map((id) => {
    const workflow = workflows.find((entry) => entry.id === id)
    return workflow ? quote(workflow.name) : t('githubRepositories.deletedWorkflow')
  })
  // In the order of the list, not in that of the save.
  const known = list.statuses.filter((status) => rule.sourceStatusIds.includes(status.id))
  const sources = known.map((status) => quote(status.name))
  if (sources.length < rule.sourceStatusIds.length)
    sources.push(t('githubRepositories.deletedStatus'))

  const count = Math.max(1, names.length)
  const required = names.length ? formatList(names) : t('githubRepositories.rule.workflowToChoose')
  const from = sources.length ? formatChoice(sources) : t('githubRepositories.statusToChoose')
  const target = rule.targetStatusId
    ? statusName(list, rule.targetStatusId)
    : t('githubRepositories.statusToChoose')
  const branch = rule.branch?.trim()
  return branch
    ? t('githubRepositories.rule.textOnBranch', {
        count,
        workflows: required,
        branch: quote(branch),
        sources: from,
        target,
      })
    : t('githubRepositories.rule.text', { count, workflows: required, sources: from, target })
}

/** Status applied when a pull request is merged, with the same default as the server. */
function mergeStatusId(list: GitHubListChoice) {
  if (list.pullRequestClosingStatusId) return list.pullRequestClosingStatusId
  return (
    list.statuses.find((status) => status.group === 'done') ??
    list.statuses.find((status) => status.group === 'closed')
  )?.id
}

/** Word that GitHub and Girdra read in a pull request: never translated. */
const CLOSING_KEYWORD = 'Closes' // i18n-ignore

/** Everything a repository triggers, one sentence per automation. */
export function describeAutomations(
  mapping: GitHubListMapping,
  lists: readonly GitHubListChoice[],
): Automation[] {
  const list = lists.find((entry) => entry.id === mapping.listId)
  if (!list) return []
  const open = statusName(list, mapping.openStatusId)
  const automations: Automation[] = [
    {
      kind: 'issue-open',
      text: t('githubRepositories.automation.issueOpen', { list: quote(list.name), status: open }),
    },
    {
      kind: 'issue-closed',
      text: t('githubRepositories.automation.issueClosed', {
        closed: statusName(list, mapping.closedStatusId),
        open,
      }),
    },
  ]
  const merged = mergeStatusId(list)
  // A GitHub Actions rule replaces closing on merge, even when paused.
  if (mapping.workflowRules.length === 0 && merged)
    automations.push({
      kind: 'pull-request',
      text: t('githubRepositories.automation.pullRequest', {
        keyword: quote(CLOSING_KEYWORD),
        status: statusName(list, merged),
      }),
    })
  for (const rule of mapping.workflowRules)
    automations.push({
      kind: 'workflow',
      text: describeWorkflowRule(rule, list, mapping.workflows),
      paused: rule.paused === true,
    })
  return automations
}

const EVENT_LABELS: Record<string, string> = {
  issues: t('githubRepositories.event.issue'),
  pull_request: t('githubRepositories.event.pullRequest'),
  pull_request_review: t('githubRepositories.event.review'),
  push: t('githubRepositories.event.push'),
  workflow_run: t('githubRepositories.event.workflowRun'),
  workflow_job: t('githubRepositories.event.workflowJob'),
  check_run: t('githubRepositories.event.checkRun'),
}

export const eventLabel = (event: string) => EVENT_LABELS[event] ?? event

const sameRepository = (left: string | undefined, right: string) =>
  left?.toLowerCase() === right.toLowerCase()

export function repositoryRow(
  mapping: GitHubListMapping,
  lists: readonly GitHubListChoice[],
  syncErrors: GitHubSyncRun['errors'] = [],
  now = Date.now(),
): RepositoryRow {
  const problems: string[] = []
  const statusMappingError = serverMessage(
    mapping.statusMappingErrorDetail,
    mapping.statusMappingError,
  )
  const workflowRuleError = serverMessage(
    mapping.workflowRuleErrorDetail,
    mapping.workflowRuleError,
  )
  if (statusMappingError)
    problems.push(t('githubRepositories.problem.mapping', { error: statusMappingError }))
  if (workflowRuleError && workflowRuleError !== statusMappingError)
    problems.push(t('githubRepositories.problem.rule', { error: workflowRuleError }))
  if (mapping.lastEvent?.status === 'failed')
    problems.push(
      serverMessage(mapping.lastEvent.errorDetail, mapping.lastEvent.error)
        ? t('githubRepositories.problem.event', {
            error: serverMessage(mapping.lastEvent.errorDetail, mapping.lastEvent.error),
          })
        : t('githubRepositories.problem.eventUnknown'),
    )
  const failures = syncErrors.filter((entry) =>
    sameRepository(entry.repository, mapping.repository),
  )
  if (failures.length)
    problems.push(
      failures.length > 1
        ? t('githubRepositories.problem.syncMany', {
            error: serverMessage(failures[0]!, failures[0]!.message),
            count: failures.length - 1,
          })
        : t('githubRepositories.problem.sync', {
            error: serverMessage(failures[0]!, failures[0]!.message),
          }),
    )

  const received = mapping.lastEvent ? Date.parse(mapping.lastEvent.receivedAt) : 0
  const health = problems.length
    ? 'error'
    : !mapping.listId
      ? 'unlinked'
      : now - received > QUIET_AFTER_DAYS * 86_400_000
        ? 'quiet'
        : 'ok'
  return { mapping, health, problems, automations: describeAutomations(mapping, lists) }
}

export function sortRows(rows: readonly RepositoryRow[]): RepositoryRow[] {
  return [...rows].sort(
    (left, right) =>
      HEALTH_ORDER.indexOf(left.health) - HEALTH_ORDER.indexOf(right.health) ||
      compareText(left.mapping.repository, right.mapping.repository),
  )
}

const fold = (value: string) =>
  value
    .normalize('NFD')
    .replace(/\p{Diacritic}/gu, '')
    .toLowerCase()

/** Search in the name of the repository and that of its list, ignoring accents and case. */
export function matchesSearch(row: RepositoryRow, search: string) {
  const text = fold(`${row.mapping.repository} ${row.mapping.listName ?? ''}`)
  return fold(search)
    .split(/\s+/)
    .every((word) => text.includes(word))
}
