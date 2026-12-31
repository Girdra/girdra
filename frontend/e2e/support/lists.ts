import type { Page, Route } from '@playwright/test'

const now = '2026-08-22T12:00:00.000Z'
const offlineCacheKey = btoa(String.fromCharCode(...new Uint8Array(32).fill(23)))
  .replace(/\+/g, '-')
  .replace(/\//g, '_')
export const statuses = [
  { id: 's1', name: 'À faire', color: 'gray', group: 'active' },
  { id: 's2', name: 'En cours', color: 'blue', group: 'active' },
  { id: 's3', name: 'Terminé', color: 'green', group: 'done' },
]
export const list = {
  id: 'list-1',
  spaceId: 'space-1',
  ownerId: 'e2e@girdra.test',
  name: 'Maison',
  description: 'Chantiers',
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
export const baseItem = {
  listId: 'list-1',
  ownerId: 'e2e@girdra.test',
  type: 'task',
  description: '',
  fields: {},
  createdAt: now,
  updatedAt: now,
}

export type Item = typeof baseItem & {
  id: string
  publicId?: string
  title: string
  status: string
  order: number
  version: number
  parentId?: string
  depth?: number
  isParent?: boolean
}

const json = (route: Route, body: unknown, status = 200) =>
  route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) })

/** API simulée d'une liste « Maison » à deux éléments ; renvoie les requêtes d'écriture reçues. */
export async function mockApp(
  page: Page,
  initial?: Item[],
  /** Statuts HTTP à renvoyer, dans l'ordre, aux prochaines écritures d'un élément (409 : conflit). */
  failures: number[] = [],
  /** Types de tâches déjà configurés. */
  taskTypes: Array<Record<string, unknown>> = [],
  /** Modèles d'items déjà enregistrés. */
  itemTemplates: Array<Record<string, unknown>> = [],
  /** Règles de récurrence déjà enregistrées (clés camelCase, comme les lectures du serveur). */
  recurrences: Array<Record<string, unknown>> = [],
) {
  let items: Item[] = initial ?? [
    {
      ...baseItem,
      id: 'item-1',
      title: 'Rédiger le devis',
      status: 'À faire',
      order: 1024,
      version: 1,
    },
    {
      ...baseItem,
      id: 'item-2',
      title: 'Peindre le salon',
      status: 'En cours',
      order: 1024,
      version: 1,
    },
  ]
  const requests: Array<{ method: string; path: string; body?: Record<string, unknown> }> = []
  const itemLinks: Array<Record<string, unknown>> = []
  const itemLinkHistory: Array<Record<string, unknown>> = []
  let appPreferences: { version: number; pinned: string[]; github?: unknown } = {
    version: 1,
    pinned: [],
  }

  await page.route('**/api/**', async (route) => {
    const request = route.request()
    const requestUrl = new URL(request.url())
    const { pathname: path } = requestUrl
    const method = request.method()
    const body = request.postData()
      ? (request.postDataJSON() as Record<string, unknown>)
      : undefined
    if (method !== 'GET') requests.push({ method, path, ...(body ? { body } : {}) })

    if (path === '/api/auth/refresh') return json(route, { accessToken: 'e2e' })
    if (path === '/api/auth/session')
      return json(route, { authenticated: true, email: 'e2e@girdra.test', name: 'E2E' })
    if (path === '/api/v1/sync/cache-key')
      return json(route, {
        key: offlineCacheKey,
        keyId: 'e2e-cache-key-v1',
        algorithm: 'HKDF-SHA-256/AES-GCM-256',
      })
    if (path === '/api/v1/apps/preferences') {
      // Comme le serveur : une partie absente du corps est conservée.
      if (method === 'PUT')
        appPreferences = {
          version: appPreferences.version + 1,
          pinned: (body?.pinned as string[] | undefined) ?? appPreferences.pinned,
          ...(body?.github || appPreferences.github
            ? { github: body?.github ?? appPreferences.github }
            : {}),
        }
      return json(route, appPreferences)
    }
    if (path === '/api/v1/lists') return json(route, [list])
    if (path === '/api/v1/github/issue-links')
      return json(route, [
        {
          issueUrl: 'https://github.com/org/repo/issues/13',
          state: 'closed',
        },
      ])
    if (path === '/api/v1/items' && method === 'GET') return json(route, items)
    const itemLinksMatch = path.match(/^\/api\/v1\/items\/([^/]+)\/links(?:\/(history))?$/)
    if (itemLinksMatch && method === 'GET') {
      if (itemLinksMatch[2]) return json(route, itemLinkHistory)
      return json(
        route,
        itemLinks.filter((link) => !link.archivedAt),
      )
    }
    if (path === '/api/v1/relation-choices' && requestUrl.searchParams.get('domain') === 'item') {
      const query = (requestUrl.searchParams.get('q') ?? '').toLowerCase()
      return json(
        route,
        items
          .filter(
            (entry) =>
              entry.id !== itemLinksMatch?.[1] &&
              (entry.title.toLowerCase().includes(query) ||
                (entry.publicId ?? '').toLowerCase().includes(query)),
          )
          .map((entry) => ({
            domain: 'item',
            id: entry.id,
            label: `${entry.publicId ?? entry.id} · ${entry.title}`,
            available: true,
            archived: false,
          })),
      )
    }
    if (itemLinksMatch && method === 'POST' && !itemLinksMatch[2]) {
      const link = {
        id: `link-${itemLinks.length + 1}`,
        ownerId: 'e2e@girdra.test',
        itemId: itemLinksMatch[1],
        version: 1,
        createdAt: now,
        updatedAt: now,
        ...body,
        target: body?.targetItemId
          ? (() => {
              const target = items.find((entry) => entry.id === body.targetItemId)
              return target
                ? {
                    id: target.id,
                    publicId: target.publicId,
                    title: target.title,
                    status: target.status,
                    archived: false,
                  }
                : undefined
            })()
          : undefined,
      }
      itemLinks.push(link)
      itemLinkHistory.push({
        linkId: link.id,
        kind: link.kind,
        action: 'created',
        actor: 'e2e@girdra.test',
        at: now,
      })
      return json(route, link)
    }
    const itemLinkMatch = path.match(/^\/api\/v1\/items\/([^/]+)\/links\/([^/]+)(?:\/archive)?$/)
    if (itemLinkMatch && method === 'POST') {
      const link = itemLinks.find((entry) => entry.id === itemLinkMatch[2])
      if (link) link.archivedAt = now
      return json(route, link ?? {})
    }
    if (itemLinkMatch && method === 'PUT') {
      const link = itemLinks.find((entry) => entry.id === itemLinkMatch[2])
      if (link) Object.assign(link, body, { version: Number(link.version) + 1 })
      return json(route, link ?? {})
    }
    if (path === '/api/v1/items' && method === 'GET') return json(route, items)
    if (path === '/api/v1/items/bulk-update' && method === 'POST') {
      const targets = body?.items as Array<{ id: string; version: number; order?: number }>
      const changes = (body?.changes ?? {}) as Record<string, unknown>
      const updated = targets.map((target) => {
        const current = items.find((entry) => entry.id === target.id)!
        const saved = {
          ...current,
          ...changes,
          ...(target.order !== undefined ? { order: target.order } : {}),
          version: current.version + 1,
          completedAt: changes.status === 'Terminé' ? now : null,
        }
        items = items.map((entry) => (entry.id === saved.id ? (saved as Item) : entry))
        return {
          id: saved.id,
          version: saved.version,
          order: saved.order,
          completedAt: saved.completedAt,
        }
      })
      return json(route, { items: updated })
    }
    if (path === '/api/v1/items' && method === 'POST') {
      const created: Item = {
        ...baseItem,
        id: `item-${items.length + 1}`,
        title: String(body?.title),
        status: 'À faire',
        order: 4096,
        version: 1,
      }
      items = [...items, created]
      return json(route, created, 201)
    }
    const parentMatch = path.match(/^\/api\/v1\/items\/([^/]+)\/parent$/)
    if (parentMatch && method === 'PUT') {
      const current = items.find((entry) => entry.id === parentMatch[1])!
      const { parentId: _removed, ...rest } = current
      const saved: Item = {
        ...rest,
        version: current.version + 1,
        ...(body?.parentId ? { parentId: String(body.parentId) } : {}),
      }
      items = items.map((entry) => (entry.id === saved.id ? saved : entry))
      return json(route, saved)
    }
    const itemMatch = path.match(/^\/api\/v1\/items\/([^/]+)(\/archive)?$/)
    if (itemMatch && method === 'GET') {
      const current = items.find((entry) => entry.id === itemMatch[1])
      return current ? json(route, current) : json(route, { detail: 'not found' }, 404)
    }
    if (itemMatch && method === 'PUT' && failures.length) {
      const status = failures.shift()!
      // la version du serveur avance : le brouillon du client est périmé
      items = items.map((entry) =>
        entry.id === itemMatch[1]
          ? { ...entry, title: `${entry.title} (serveur)`, version: 9 }
          : entry,
      )
      return json(route, { title: 'Erreur', status, detail: 'refusé' }, status)
    }
    if (itemMatch && method === 'PUT') {
      const saved = {
        ...items.find((entry) => entry.id === itemMatch[1])!,
        ...body,
        version: 2,
      } as Item
      items = items.map((entry) => (entry.id === saved.id ? saved : entry))
      return json(route, saved)
    }
    if (itemMatch?.[2] && method === 'POST') {
      const archived = { ...items.find((entry) => entry.id === itemMatch[1])!, archivedAt: now }
      items = items.filter((entry) => entry.id !== archived.id)
      return json(route, archived)
    }
    if (path === '/api/v1/task-types' && method === 'GET') return json(route, taskTypes)
    if (path === '/api/v1/task-types' && method === 'POST') {
      const created = {
        id: `type-${taskTypes.length + 1}`,
        singularName: body?.name,
        pluralName: body?.name,
        icon: '',
        color: '',
        description: '',
        order: taskTypes.length + 1,
        statuses: [],
        fields: [],
        defaultForLists: false,
        active: true,
        version: 1,
        ...body,
      }
      taskTypes.push(created)
      return json(route, created)
    }
    if (path === '/api/v1/task-types/base-task/replace' && method === 'POST') {
      const target = taskTypes.find((entry) => entry.id === body?.targetTypeId)
      if (target) {
        for (const entry of taskTypes) {
          if (entry.id !== target.id && entry.defaultForLists) {
            Object.assign(entry, { defaultForLists: false, version: Number(entry.version) + 1 })
          }
        }
        Object.assign(target, { defaultForLists: true, version: Number(target.version) + 1 })
      }
      return json(route, target ?? {})
    }
    const typeMatch = path.match(
      /^\/api\/v1\/task-types\/([^/]+)(\/archive|\/restore|\/replace-and-archive)?$/,
    )
    if (typeMatch) {
      const current = taskTypes.find((entry) => entry.id === typeMatch[1])!
      let next = { ...current }
      if (typeMatch[2] === '/archive') next = { ...current, archivedAt: now }
      else if (typeMatch[2] === '/restore') next = { ...current, archivedAt: null }
      else if (typeMatch[2] === '/replace-and-archive') {
        const target = taskTypes.find((entry) => entry.id === body?.targetTypeId)
        if (target && current.defaultForLists && !target.defaultForLists)
          Object.assign(target, { defaultForLists: true, version: Number(target.version) + 1 })
        next = { ...current, archivedAt: now, defaultForLists: false }
      } else next = { ...current, ...body }
      Object.assign(current, next, { version: Number(current.version) + 1 })
      return json(route, current)
    }
    if (path === '/api/v1/recurrence-rules' && method === 'GET') {
      const targetId = requestUrl.searchParams.get('targetId')
      return json(
        route,
        recurrences.filter((rule) => rule.targetId === targetId && !rule.archivedAt),
      )
    }
    if (path === '/api/v1/recurrence-rules/preview' && method === 'POST') {
      // le serveur calcule : le mock renvoie des échéances fixes, le client ne les recalcule pas
      return json(route, {
        occurrences: ['2026-11-02T00:00:00Z', '2026-11-05T00:00:00Z', '2026-11-09T00:00:00Z'],
      })
    }
    if (path === '/api/v1/recurrence-rules' && method === 'POST') {
      const created = { id: `rule-${recurrences.length + 1}`, paused: false, version: 1, ...body }
      recurrences.push(created)
      // les écritures répondent avec les clés Go historiques
      return json(route, {
        ID: created.id,
        Target: 'task',
        TargetID: created.targetId,
        Frequency: created.frequency,
        Interval: created.interval,
        Weekdays: created.weekdays ?? null,
        StartAt: created.startAt,
        Strategy: created.strategy,
        Paused: false,
        Version: 1,
        ArchivedAt: null,
      })
    }
    const ruleMatch = path.match(/^\/api\/v1\/recurrence-rules\/([^/]+)\/(pause|resume|archive)$/)
    if (ruleMatch && method === 'POST') {
      const rule = recurrences.find((entry) => entry.id === ruleMatch[1])!
      if (ruleMatch[2] === 'pause') rule.paused = true
      if (ruleMatch[2] === 'resume') rule.paused = false
      if (ruleMatch[2] === 'archive') rule.archivedAt = now
      rule.version = Number(rule.version) + 1
      return json(route, rule)
    }
    if (path === '/api/v1/item-templates' && method === 'GET') return json(route, itemTemplates)
    if (path === '/api/v1/item-templates' && method === 'POST') {
      const created = {
        id: `template-${itemTemplates.length + 1}`,
        description: '',
        body: '',
        defaultStatus: '',
        fields: [],
        relations: [],
        provenance: 'personal',
        version: 1,
        ...body,
      }
      itemTemplates.push(created)
      return json(route, created)
    }
    const templateMatch = path.match(/^\/api\/v1\/item-templates\/([^/]+)(\/archive|\/restore)?$/)
    if (templateMatch) {
      const current = itemTemplates.find((entry) => entry.id === templateMatch[1])!
      const next =
        templateMatch[2] === '/archive'
          ? { ...current, archivedAt: now }
          : templateMatch[2] === '/restore'
            ? { ...current, archivedAt: null }
            : { ...current, ...body }
      Object.assign(current, next, { version: Number(current.version) + 1 })
      return json(route, current)
    }
    if (path === '/api/v1/fields') return json(route, [])
    if (['/api/v1/spaces', '/api/v1/folders'].includes(path)) return json(route, [])
    if (path.startsWith('/api/v1/')) return json(route, [])
    return route.continue()
  })
  return requests
}
