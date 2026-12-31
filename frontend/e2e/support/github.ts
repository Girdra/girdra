/** Simulated GitHub connector: repositories, linked lists and rules, saved like the server does. */
import type { Page, Route } from '@playwright/test'

export type Rule = {
  workflowIds: number[]
  branch?: string
  sourceStatusIds: string[]
  targetStatusId: string
  paused?: boolean
}
export type Mapping = {
  repository: string
  listId?: string
  listName?: string
  openStatusId?: string
  closedStatusId?: string
  statusMappingError?: string
  workflowRuleError?: string
  workflows: Array<{ id: number; name: string; state: string }>
  workflowRules: Rule[]
  lastEvent?: { event: string; status: string; receivedAt: string; error?: string }
}

const ago = (minutes: number) => new Date(Date.now() - minutes * 60_000).toISOString()

export const githubLists = [
  { id: 'dev', name: 'Développement' },
  { id: 'web', name: 'Site public' },
].map((list) => ({
  ...list,
  statuses: [
    { id: 'todo', name: 'À faire', group: 'active' },
    { id: 'doing', name: 'En cours', group: 'active' },
    { id: 'testing', name: 'À tester', group: 'active' },
    { id: 'done', name: 'Terminé', group: 'done' },
  ],
}))

const workflows = [
  { id: 10, name: 'CI', state: 'active' },
  { id: 11, name: 'Mise en production', state: 'active' },
]

export function linkedRepository(repository: string, extra: Partial<Mapping> = {}): Mapping {
  return {
    repository,
    listId: 'dev',
    listName: 'Développement',
    openStatusId: 'todo',
    closedStatusId: 'done',
    workflows,
    workflowRules: [],
    lastEvent: { event: 'push', status: 'processed', receivedAt: ago(130) },
    ...extra,
  }
}

const productionRule: Rule = {
  workflowIds: [10, 11],
  branch: 'main',
  sourceStatusIds: ['doing', 'testing'],
  targetStatusId: 'done',
}

/** One repository per situation: working, with a rule, in error, silent, not linked. */
export function sampleRepositories(): Mapping[] {
  return [
    linkedRepository('acme/api', {
      workflowRules: [productionRule],
      lastEvent: { event: 'workflow_run', status: 'processed', receivedAt: ago(12) },
    }),
    linkedRepository('acme/docs', {
      lastEvent: { event: 'issues', status: 'processed', receivedAt: ago(60 * 24 * 80) },
    }),
    linkedRepository('acme/mobile', {
      workflowRules: [{ ...productionRule, workflowIds: [99] }],
      workflowRuleError: 'un workflow sélectionné n’est plus disponible',
    }),
    { repository: 'acme/sandbox', workflows, workflowRules: [] },
    linkedRepository('acme/website', { listId: 'web', listName: 'Site public' }),
  ]
}

export function manyRepositories(count: number): Mapping[] {
  const samples = sampleRepositories()
  return Array.from({ length: count }, (_, index) => {
    // Mostly healthy repositories, a few in each other situation.
    const position = index % 12 < samples.length ? index % 12 : 0
    const sample = samples[position]!
    return { ...sample, repository: `acme/service-${String(index + 1).padStart(2, '0')}` }
  })
}

export async function mockGitHub(
  page: Page,
  options: {
    repositories?: Mapping[]
    connectors?: Array<Record<string, unknown>>
    syncErrors?: Array<{ repository?: string; message: string }>
    /** Status answered by the first reads of the repositories. */
    failures?: number[]
  } = {},
) {
  let version = 3
  let repositories = options.repositories ?? sampleRepositories()
  const failures = [...(options.failures ?? [])]
  const writes: Array<{ method: string; path: string; body: Record<string, unknown> }> = []
  const json = (route: Route, body: unknown, status = 200) =>
    route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) })
  const connector = () => ({
    id: 'github-1',
    ownerId: 'e2e',
    type: 'github',
    provider: 'github',
    scope: 'user',
    status: 'active',
    config: {
      appId: '421337',
      accountLogin: 'acme',
      installationId: '42',
      clientId: 'Iv1.synthetic',
      callbackUrl: 'https://girdra.example/api/sso/callback',
      appSettingsUrl: 'https://github.com/settings/apps/girdra-example',
      installUrl: 'https://github.com/apps/girdra-example/installations/new',
      repositories: repositories.map((entry) => entry.repository).join(','),
    },
    credentialsConfigured: ['accessToken', 'clientSecret', 'privateKey', 'webhookSecret'],
    version,
    createdAt: ago(9000),
    updatedAt: ago(100),
  })
  const state = () => ({ version, mappings: repositories, lists: githubLists })
  const syncRun = () => ({
    status: options.syncErrors?.length ? 'partial' : 'succeeded',
    issuesCreated: 0,
    issuesUpdated: 0,
    issuesSkipped: 0,
    pullRequests: 0,
    pullRequestsSkipped: 0,
    errors: options.syncErrors ?? [],
  })

  await page.route(/\/api\/v1\/connectors(\/.*|\?.*)?$/, async (route) => {
    const request = route.request()
    const path = new URL(request.url()).pathname.replace('/api/v1/connectors', '')
    const method = request.method()
    const body = (request.postData() ? request.postDataJSON() : {}) as Record<string, unknown>
    if (method !== 'GET') writes.push({ method, path, body })

    if (path === '') return json(route, options.connectors ?? [connector()])
    if (path.endsWith('/github/app-grant'))
      return json(route, {
        checkable: true,
        upToDate: true,
        manifestVersion: '4',
        appPermissions: [],
        appEvents: [],
        installationPermissions: [],
        installationEvents: [],
      })
    if (path.endsWith('/github/list-mappings') && method === 'GET') {
      const status = failures.shift()
      return status
        ? json(route, { detail: 'L’autorisation GitHub a expiré.', status }, status)
        : json(route, state())
    }
    if (path.endsWith('/github/list-mappings')) {
      const name = String(body.repository ?? '')
      const listId = (body.mappings as Record<string, string>)[name]
      const statuses = (
        body.statusMappings as Record<string, { open: string; closed: string }> | undefined
      )?.[name]
      const rules = (body.workflowRules as Record<string, Rule[]> | undefined)?.[name]
      version += 1
      repositories = repositories.map((entry) => {
        if (entry.repository !== name) return entry
        const base = {
          repository: name,
          workflows: entry.workflows,
          workflowRules: [],
          ...(entry.lastEvent ? { lastEvent: entry.lastEvent } : {}),
        }
        if (!listId) return base
        return {
          ...base,
          listId,
          listName: githubLists.find((list) => list.id === listId)?.name ?? '',
          openStatusId: statuses?.open ?? '',
          closedStatusId: statuses?.closed ?? '',
          workflowRules: rules ?? [],
        }
      })
      return json(route, state())
    }
    if (path.endsWith('/github/installations')) return json(route, [{ id: 42, login: 'acme' }])
    if (path.endsWith('/repositories'))
      return json(
        route,
        [...repositories.map((entry) => entry.repository), 'acme/new-project'].map(
          (fullName, index) => ({ id: index + 1, nodeId: `R_${index}`, fullName, private: true }),
        ),
      )
    if (path.endsWith('/github/sync-status') || path.endsWith('/github/sync-issues'))
      return json(route, syncRun())
    if (path.endsWith('/github/configure')) return json(route, connector())
    return json(route, [])
  })
  return writes
}
