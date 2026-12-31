/** API simulée avec état pour les vues enregistrées : versions optimistes, conflit 409, écriture lente. */
import type { Page, Route } from '@playwright/test'

const now = '2026-08-22T12:00:00.000Z'
const completedDaysAgo = (days: number) => new Date(Date.now() - days * 86_400_000).toISOString()
const statuses = [
  { id: 's1', name: 'À faire', color: 'gray', group: 'active' },
  { id: 's2', name: 'En cours', color: 'blue', group: 'active' },
  { id: 's3', name: 'Terminé', color: 'green', group: 'done' },
]
const list = {
  id: 'list-1',
  ownerId: 'e',
  name: 'Maison',
  description: '',
  domain: 'tasks',
  icon: 'home',
  color: 'blue',
  visibility: 'private',
  statuses,
  commands: [],
  version: 1,
  createdAt: now,
  updatedAt: now,
}
const fields = [
  {
    id: 'f-prio',
    listId: 'list-1',
    name: 'Priorité',
    type: 'select',
    options: ['Haute', 'Moyenne', 'Basse'],
    version: 1,
    order: 1,
  },
  { id: 'f-cost', listId: 'list-1', name: 'Coût', type: 'number', version: 1, order: 2 },
  { id: 'f-ok', listId: 'list-1', name: 'Validé', type: 'checkbox', version: 1, order: 3 },
]
const titles = [
  'Rédiger le devis',
  'Peindre le salon',
  'Changer la chaudière',
  'Réparer la fuite',
  'Acheter des ampoules',
  'Tondre la pelouse',
  'Nettoyer la gouttière',
  'Ranger le garage',
]
const st = ['À faire', 'En cours', 'Terminé']
const pr = ['Haute', 'Moyenne', 'Basse', undefined]
const items = titles.map((title, i) => ({
  id: `item-${i + 1}`,
  ...(i === 0
    ? { publicId: 'HS-401', showPullRequestBadge: false }
    : i === 1
      ? { publicId: 'HS-402' }
      : i === 2
        ? { publicId: 'HS-403' }
        : {}),
  listId: 'list-1',
  ownerId: 'e',
  type: i % 3 === 0 ? 'bug' : 'task',
  description: '',
  title,
  status: st[i % 3],
  order: (i + 1) * 1024,
  version: 1,
  createdAt: now,
  updatedAt: now,
  dueAt: i % 2 ? `2026-12-0${i + 1}T00:00:00Z` : undefined,
  completedAt:
    i === 0
      ? completedDaysAgo(20)
      : i === 1
        ? completedDaysAgo(10)
        : i === 2
          ? completedDaysAgo(15)
          : i === 4
            ? completedDaysAgo(1)
            : undefined,
  fields: {
    ...(pr[i % 4] ? { 'f-prio': { type: 'select', option: pr[i % 4] } } : {}),
    'f-cost': { type: 'number', number: (i * 37) % 100 },
    ...(i % 2 ? { 'f-ok': { type: 'checkbox', checkbox: true } } : {}),
  },
}))

export async function mockViews(page: Page, opts: { putDelay?: number } = {}) {
  let views: Array<Record<string, unknown>> = []
  const writes: Array<{ method: string; path: string; body: Record<string, unknown>; at: number }> =
    []
  let conflicts = 0
  let badgeBatchCalls = 0
  let linkBadgeCalls = 0
  const badgeBatchPublicIDs: string[][] = []
  const reply = (route: Route, body: unknown, status = 200) =>
    route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) })
  await page.route('**/api/**', async (route) => {
    const request = route.request()
    const url = new URL(request.url())
    const method = request.method()
    const p = url.pathname
    if (!p.startsWith('/api/')) return route.continue()
    if (p === '/api/auth/refresh') return reply(route, { accessToken: 'e2e' })
    if (p === '/api/auth/session')
      return reply(route, { authenticated: true, email: 'e2e@girdra.test', name: 'E2E' })
    if (p === '/api/v1/items/pull-requests/batch' && method === 'POST') {
      badgeBatchCalls += 1
      const { publicIds } = request.postDataJSON() as { publicIds: string[] }
      badgeBatchPublicIDs.push(publicIds)
      const samplePull = {
        repository: 'Acme/girdra',
        number: 472,
        title: 'Combiner les filtres de vue',
        url: 'https://github.com/Acme/girdra/pull/472',
        state: 'open',
        draft: false,
        merged: false,
        closing: false,
        reviewState: 'pending',
        checksState: 'pending',
        updatedAt: now,
      }
      return reply(
        route,
        publicIds.map((publicId) => ({
          publicId,
          pullRequests: publicId === 'HS-402' || publicId === 'HS-403' ? [samplePull] : [],
        })),
      )
    }
    if (p === '/api/v1/item-link-badges' && method === 'GET') {
      linkBadgeCalls += 1
      return reply(route, {})
    }
    if (p === '/api/v1/lists') return reply(route, [list])
    if (p === '/api/v1/items') return reply(route, items)
    if (p === '/api/v1/fields') return reply(route, fields)
    if (p === '/api/v1/saved-views' && method === 'GET') return reply(route, views)
    if (p === '/api/v1/saved-views/ensure-standard' && method === 'POST') {
      const { listId } = request.postDataJSON() as { listId: string }
      for (const [order, s] of [
        ['list', 'Liste', 'status'],
        ['board', 'Board', 'status'],
        ['table', 'Tableau', ''],
      ].entries()) {
        const id = `house:install:${listId}:${s[0]}`
        if (views.some((v) => v.id === id)) continue
        views.push({
          id,
          ownerId: 'e',
          name: s[1],
          domain: 'follow_up_list',
          filters: {},
          sort: '',
          groupBy: s[2],
          density: 'confortable',
          pinned: true,
          default: s[0] === 'list',
          order: order + 1,
          version: 1,
          location: { level: 'list', id: listId },
          configuration: {
            kind: s[0],
            listIds: [listId],
            columns: [{ field: 'title' }, { field: 'status' }, { field: 'dueAt' }],
            filters: [],
            sorts: [],
            groupBy: s[2] || undefined,
            density: 'comfortable',
          },
        })
      }
      for (const [kind, name, icon] of [
        ['cards', 'Cartes', 'layout-grid'],
        ['calendar', 'Calendrier', 'calendar-days'],
      ]) {
        const id = `e2e:${listId}:${kind}`
        if (views.some((view) => view.id === id)) continue
        views.push({
          id,
          ownerId: 'e',
          name,
          domain: 'follow_up_list',
          filters: {},
          sort: '',
          groupBy: '',
          density: 'comfortable',
          pinned: true,
          default: false,
          order: views.length + 1,
          version: 1,
          location: { level: 'list', id: listId },
          icon,
          configuration: {
            kind,
            listIds: [listId],
            columns: [{ field: 'title' }, { field: 'status' }, { field: 'dueAt' }],
            filters: [],
            sorts: [],
            density: 'comfortable',
          },
        })
      }
      return reply(route, views)
    }
    if (p === '/api/v1/saved-views' && method === 'POST') {
      const body = request.postDataJSON()
      writes.push({ method, path: p, body, at: Date.now() })
      const created = { ...body, id: `view-${views.length + 1}`, ownerId: 'e', version: 1 }
      views.push(created)
      return reply(route, created)
    }
    const m = p.match(/^\/api\/v1\/saved-views\/([^/]+)$/)
    if (m && method === 'PUT') {
      const body = request.postDataJSON()
      writes.push({ method, path: p, body, at: Date.now() })
      if (opts.putDelay) await new Promise((r) => setTimeout(r, opts.putDelay))
      const current = views.find((v) => v.id === decodeURIComponent(m[1]!))
      if (current && current.version !== body.version) {
        conflicts += 1
        return reply(route, { title: 'conflit' }, 409)
      }
      const updated = {
        ...body,
        id: decodeURIComponent(m[1]!),
        ownerId: 'e',
        version: Number(body.version) + 1,
      }
      views = views.map((v) => (v.id === updated.id ? updated : v))
      return reply(route, updated)
    }
    return reply(route, [])
  })
  return {
    writes,
    views: () => views,
    conflicts: () => conflicts,
    badgeBatchCalls: () => badgeBatchCalls,
    badgeBatchPublicIDs: () => badgeBatchPublicIDs,
    linkBadgeCalls: () => linkBadgeCalls,
  }
}
