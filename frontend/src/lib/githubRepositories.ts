import type {
  GitHubListChoice,
  GitHubListMapping,
  GitHubSyncRun,
  GitHubWorkflowOption,
  GitHubWorkflowStatusRule,
} from '@/types/api'
import type { StatusKind } from '@/lib/statusKind'
import type { Tone } from '@/lib/tones'

/** État d'un dépôt relié à Girdra, du plus au moins préoccupant. */
export type RepositoryHealth = 'error' | 'quiet' | 'unlinked' | 'ok'

export const HEALTH_DISPLAY: Record<
  RepositoryHealth,
  { label: string; filter: string; kind: StatusKind; tone: Tone }
> = {
  error: { label: 'À corriger', filter: 'À corriger', kind: 'blocked', tone: 'red' },
  quiet: { label: 'Silencieux', filter: 'Silencieux', kind: 'review', tone: 'amber' },
  unlinked: { label: 'Sans liste', filter: 'Sans liste', kind: 'later', tone: 'slate' },
  ok: { label: 'Actif', filter: 'Actifs', kind: 'done', tone: 'green' },
}

/** Les dépôts à regarder d'abord, puis ceux qui fonctionnent, puis ceux qui ne font rien. */
const HEALTH_ORDER: RepositoryHealth[] = ['error', 'quiet', 'ok', 'unlinked']

/** Au-delà, un dépôt relié qui ne reçoit plus rien mérite une vérification. */
export const QUIET_AFTER_DAYS = 30

export type Automation = {
  kind: 'issue-open' | 'issue-closed' | 'pull-request' | 'workflow'
  text: string
  paused?: boolean
}

export type RepositoryRow = {
  mapping: GitHubListMapping
  health: RepositoryHealth
  /** Ce qui ne va pas, prêt à lire ; vide pour un dépôt sain ou sans liste. */
  problems: string[]
  automations: Automation[]
}

/** Espaces insécables : un guillemet ne reste jamais seul en bout de ligne. */
const quote = (value: string) => `«\u00a0${value}\u00a0»`

/** « a », « a et b », « a, b et c ». */
function enumerate(values: string[], word: 'et' | 'ou') {
  if (values.length < 2) return values.join('')
  return `${values.slice(0, -1).join(', ')} ${word} ${values.at(-1)}`
}

const statusName = (list: GitHubListChoice, id: string | undefined) => {
  const status = list.statuses.find((entry) => entry.id === id)
  return status ? quote(status.name) : 'un statut supprimé'
}

/** Règle GitHub Actions en une phrase ; un choix absent ou supprimé reste visible. */
export function describeWorkflowRule(
  rule: GitHubWorkflowStatusRule,
  list: GitHubListChoice,
  workflows: readonly GitHubWorkflowOption[],
): string {
  const names = rule.workflowIds.map((id) => {
    const workflow = workflows.find((entry) => entry.id === id)
    return workflow ? quote(workflow.name) : 'un workflow supprimé'
  })
  // Dans l'ordre de la liste, pas dans celui de l'enregistrement.
  const known = list.statuses.filter((status) => rule.sourceStatusIds.includes(status.id))
  const sources = known.map((status) => quote(status.name))
  if (sources.length < rule.sourceStatusIds.length) sources.push('un statut supprimé')

  const event = names.length
    ? `Quand ${enumerate(names, 'et')} ${names.length > 1 ? 'réussissent' : 'réussit'}`
    : 'Quand un workflow à choisir réussit'
  const branch = rule.branch?.trim() ? ` sur la branche ${quote(rule.branch.trim())}` : ''
  const from = sources.length ? enumerate(sources, 'ou') : 'un statut à choisir'
  const to = rule.targetStatusId ? statusName(list, rule.targetStatusId) : 'un statut à choisir'
  return `${event}${branch}, les cartes citées par les pull requests fusionnées passent ${from.startsWith('un ') ? 'd’' : 'de '}${from} à ${to}.`
}

/** Statut appliqué à la fusion d'une pull request, avec le même défaut que le serveur. */
function mergeStatusId(list: GitHubListChoice) {
  if (list.pullRequestClosingStatusId) return list.pullRequestClosingStatusId
  return (
    list.statuses.find((status) => status.group === 'done') ??
    list.statuses.find((status) => status.group === 'closed')
  )?.id
}

/** Tout ce qu'un dépôt déclenche, une phrase par automatisme. */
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
      text: `Quand une issue est ouverte, une carte est créée dans ${quote(list.name)} au statut ${open}.`,
    },
    {
      kind: 'issue-closed',
      text: `Quand une issue est fermée, sa carte passe à ${statusName(list, mapping.closedStatusId)}\u00a0; si elle est rouverte, la carte revient à ${open}.`,
    },
  ]
  const merged = mergeStatusId(list)
  // Une règle GitHub Actions remplace la clôture à la fusion, même en pause.
  if (mapping.workflowRules.length === 0 && merged)
    automations.push({
      kind: 'pull-request',
      text: `Quand une pull request contenant ${quote('Closes')} et le numéro d’une carte est fusionnée, la carte passe à ${statusName(list, merged)}.`,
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
  issues: 'issue',
  pull_request: 'pull request',
  pull_request_review: 'revue de pull request',
  push: 'envoi de commits',
  workflow_run: 'exécution d’un workflow',
  workflow_job: 'étape d’un workflow',
  check_run: 'vérification',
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
  if (mapping.statusMappingError)
    problems.push(`Liste ou statuts à vérifier : ${mapping.statusMappingError}`)
  if (mapping.workflowRuleError && mapping.workflowRuleError !== mapping.statusMappingError)
    problems.push(`Règle GitHub Actions à vérifier : ${mapping.workflowRuleError}`)
  if (mapping.lastEvent?.status === 'failed')
    problems.push(
      `Le dernier événement n’a pas pu être traité${mapping.lastEvent.error ? ` : ${mapping.lastEvent.error}` : '.'}`,
    )
  const failures = syncErrors.filter((entry) =>
    sameRepository(entry.repository, mapping.repository),
  )
  if (failures.length)
    problems.push(
      `La dernière synchronisation a échoué : ${failures[0]!.message}` +
        (failures.length > 1
          ? ` (et ${failures.length - 1} autre(s) erreur(s) dans le journal)`
          : ''),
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
      left.mapping.repository.localeCompare(right.mapping.repository, 'fr'),
  )
}

const fold = (value: string) =>
  value
    .normalize('NFD')
    .replace(/\p{Diacritic}/gu, '')
    .toLowerCase()

/** Recherche dans le nom du dépôt et celui de sa liste, sans accents ni casse. */
export function matchesSearch(row: RepositoryRow, search: string) {
  const text = fold(`${row.mapping.repository} ${row.mapping.listName ?? ''}`)
  return fold(search)
    .split(/\s+/)
    .every((word) => text.includes(word))
}
