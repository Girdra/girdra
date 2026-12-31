import { selectDropdown } from './support/dropdown'
import { expect, test, type Route } from '@playwright/test'
import { mockApp } from './support/lists'

const now = '2026-08-22T12:00:00.000Z'

test.describe('organisation par listes', () => {
  test('ouvre une liste même si les items d’une autre liste sont indisponibles', async ({
    page,
  }) => {
    const requestedLists: string[] = []
    const itemReadMeasurements: Array<{
      listId: string
      latencyMs: number
      responseBytes: number
    }> = []
    const activeItems = [
      {
        id: 'item-1',
        listId: 'list-1',
        type: 'task',
        title: 'Élément visible',
        status: 'À faire',
        order: 1,
        version: 1,
      },
    ]
    const activeItemsBody = JSON.stringify(activeItems)
    await page.route('**/api/auth/refresh', (route) =>
      route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: '{"accessToken":"e2e"}',
      }),
    )
    await page.route('**/api/auth/session', (route) =>
      route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ authenticated: true, email: 'e2e@girdra.test', name: 'E2E' }),
      }),
    )
    await page.route('**/api/v1/**', async (route) => {
      const request = route.request()
      const url = new URL(request.url())
      if (url.pathname === '/api/v1/lists')
        return route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify([
            { id: 'list-1', name: 'Liste active', domain: 'tasks', visibility: 'private' },
            { id: 'list-2', name: 'Liste indisponible', domain: 'tasks', visibility: 'private' },
          ]),
        })
      if (url.pathname === '/api/v1/items') {
        const listId = url.searchParams.get('listId') ?? ''
        requestedLists.push(listId)
        const unavailable = listId === 'list-2'
        const body = unavailable ? '{}' : activeItemsBody
        const startedAt = Date.now()
        await new Promise((resolve) => setTimeout(resolve, unavailable ? 100 : 20))
        itemReadMeasurements.push({
          listId,
          latencyMs: Date.now() - startedAt,
          responseBytes: new TextEncoder().encode(body).byteLength,
        })
        return route.fulfill({
          status: unavailable ? 503 : 200,
          contentType: 'application/json',
          body,
        })
      }
      if (
        url.pathname === '/api/v1/dashboards' ||
        url.pathname === '/api/v1/saved-views' ||
        url.pathname === '/api/v1/fields' ||
        url.pathname === '/api/v1/options'
      )
        return route.fulfill({ status: 200, contentType: 'application/json', body: '[]' })
      return route.fulfill({ status: 200, contentType: 'application/json', body: '[]' })
    })

    await page.goto('/listes?listId=list-1')
    await expect(page.getByText('Élément visible')).toBeVisible()
    expect(requestedLists).toEqual(['list-1'])
    expect(itemReadMeasurements).toHaveLength(1)
    expect(itemReadMeasurements[0]).toMatchObject({
      listId: 'list-1',
      responseBytes: new TextEncoder().encode(activeItemsBody).byteLength,
    })
    // Base synthétique de l’ancien Promise.all : deux requêtes, réponse active plus
    // l’erreur de la liste inutilisée, attente du délai simulé de 100 ms.
    const simulatedBeforeRequests = 2
    const simulatedBeforeBytes =
      new TextEncoder().encode(activeItemsBody).byteLength +
      new TextEncoder().encode('{}').byteLength
    const simulatedBeforeLatencyMs = 100
    expect(requestedLists.length).toBeLessThan(simulatedBeforeRequests)
    expect(
      itemReadMeasurements.reduce((sum, measurement) => sum + measurement.responseBytes, 0),
    ).toBeLessThan(simulatedBeforeBytes)
    expect(itemReadMeasurements[0]!.latencyMs).toBeLessThan(simulatedBeforeLatencyMs)
    await expect(page.getByRole('alert')).toHaveCount(0)
  })

  test('charge l’espace listes avec les bons MIME types et permet la navigation au clavier', async ({
    page,
  }) => {
    let listRequests = 0
    await page.route('**/api/auth/refresh', (route) =>
      route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: '{"accessToken":"e2e"}',
      }),
    )
    await page.route('**/api/auth/session', (route) =>
      route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ authenticated: true, email: 'e2e@girdra.test', name: 'E2E' }),
      }),
    )
    await page.route('**/api/v1/saved-views', (route) =>
      route.fulfill({ status: 200, contentType: 'application/json', body: '[]' }),
    )
    await page.route('**/api/v1/dashboards', (route) =>
      route.fulfill({ status: 200, contentType: 'application/json', body: '[]' }),
    )
    await page.route('**/api/v1/spaces', (route) =>
      route.fulfill({ status: 200, contentType: 'application/json', body: '[]' }),
    )
    await page.route('**/api/v1/folders', (route) =>
      route.fulfill({ status: 200, contentType: 'application/json', body: '[]' }),
    )
    await page.route('**/api/v1/lists**', (route) => {
      listRequests++
      return route.fulfill({
        status: listRequests <= 2 ? 503 : 200,
        contentType: 'application/json',
        body: listRequests <= 2 ? '{}' : '[]',
      })
    })

    const assetContentTypes: string[] = []
    page.on('response', (response) => {
      const resourceType = response.request().resourceType()
      if (resourceType === 'script') {
        assetContentTypes.push(response.headers()['content-type'] ?? '')
      }
    })
    const pageErrors: string[] = []
    page.on('pageerror', (error) => pageErrors.push(error.message))

    await page.goto('/listes')
    await expect(page.getByRole('heading', { name: 'Espaces et listes', level: 1 })).toBeVisible()
    await expect(page.getByRole('alert')).toContainText('Impossible de charger les listes.')
    await page.getByRole('button', { name: 'Réessayer' }).click()
    await expect(page.getByText('Aucune liste pour le moment.')).toBeVisible()

    // Sur téléphone, la navigation principale est dans le tiroir du menu.
    const menuButton = page.getByRole('button', { name: 'Ouvrir le menu' })
    if (await menuButton.isVisible()) await menuButton.click()
    const homeLink = page
      .getByRole('navigation', { name: 'Navigation principale' })
      .getByRole('link', { name: 'Accueil' })
    await homeLink.focus()
    await expect(homeLink).toBeFocused()
    await page.keyboard.press('Enter')
    await expect(page).toHaveURL('/')

    const spaRouteResponse = await page.request.get('/achats')
    expect(spaRouteResponse.headers()['content-type']).toContain('text/html')
    expect(pageErrors).toEqual([])
    expect(assetContentTypes.some((contentType) => contentType.startsWith('text/javascript'))).toBe(
      true,
    )
  })

  test('crée une liste, affiche un champ et met à jour un item typé', async ({ page }) => {
    let lists = [
      {
        id: 'list-1',
        ownerId: 'e2e@girdra.test',
        name: 'Projets',
        description: 'Éléments à suivre',
        domain: 'tasks',
        icon: 'shopping-bag',
        color: 'blue',
        visibility: 'shared',
        version: 1,
        createdAt: now,
        updatedAt: now,
      },
      {
        id: 'list-2',
        ownerId: 'e2e@girdra.test',
        name: 'Autre liste',
        domain: 'tasks',
        visibility: 'shared',
        version: 1,
        createdAt: now,
        updatedAt: now,
      },
    ]
    let item = {
      id: 'item-1',
      listId: 'list-1',
      ownerId: 'e2e@girdra.test',
      type: 'task',
      title: 'Préparer la présentation',
      description: '',
      status: 'todo',
      order: 1,
      sourceRef: { domain: 'item', id: 'source-task' },
      source: {
        available: true,
        itemId: 'source-task',
        listId: 'list-2',
        title: 'Tâche liée',
        status: 'confirmed',
        date: now,
      },
      fields: { estimation: { type: 'amount', amount: 125000 } },
      version: 1,
      createdAt: now,
      updatedAt: now,
    }
    const relatedItems = [
      {
        id: 'source-task',
        listId: 'list-2',
        ownerId: 'e2e@girdra.test',
        type: 'task',
        title: 'Source tâche',
        description: '',
        status: 'todo',
        order: 1,
        version: 1,
        createdAt: now,
        updatedAt: now,
      },
      {
        ...item,
        id: 'item-archived',
        title: 'Ancienne tâche',
        sourceRef: { domain: 'item', id: 'source-archived' },
        source: {
          available: true,
          archived: true,
          itemId: 'source-archived',
          listId: 'list-2',
          title: 'Ancienne tâche',
        },
      },
      {
        ...item,
        id: 'item-missing',
        title: 'Tâche absente',
        sourceRef: { domain: 'item', id: 'source-missing' },
        source: { available: false },
      },
      {
        ...item,
        id: 'item-related',
        title: 'Autre tâche liée',
        sourceRef: { domain: 'item', id: 'source-related' },
        source: {
          available: true,
          itemId: 'source-related',
          listId: 'list-2',
          title: 'Autre tâche liée',
        },
      },
      {
        ...item,
        id: 'item-follow-up-list',
        title: 'Suivi du projet',
        sourceRef: { domain: 'follow_up_list', id: 'list-1' },
        source: { available: true, title: 'Suivi du projet' },
      },
    ]
    await page.route('**/api/**', async (route) => {
      const request = route.request()
      const url = new URL(request.url())
      if (!url.pathname.startsWith('/api/')) return route.continue()
      if (request.method() === 'POST' && url.pathname === '/api/auth/refresh') {
        return route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: '{"accessToken":"e2e"}',
        })
      }
      if (url.pathname === '/api/auth/session') {
        return route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({ authenticated: true, email: 'e2e@girdra.test', name: 'E2E' }),
        })
      }
      if (request.method() === 'GET' && url.pathname === '/api/v1/lists') {
        return route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify(lists),
        })
      }
      if (
        request.method() === 'GET' &&
        (url.pathname === '/api/v1/saved-views' || url.pathname === '/api/v1/dashboards')
      ) {
        return route.fulfill({ status: 200, contentType: 'application/json', body: '[]' })
      }
      if (request.method() === 'POST' && url.pathname === '/api/v1/lists') {
        const body = request.postDataJSON() as Record<string, unknown>
        const created = { ...lists[0], ...body, id: 'list-2', name: 'Liste créée', version: 1 }
        lists = [...lists, created]
        return route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify(created),
        })
      }
      if (request.method() === 'GET' && url.pathname === '/api/v1/items') {
        return route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify([item, ...relatedItems]),
        })
      }
      if (request.method() === 'PUT' && url.pathname === '/api/v1/items/item-1') {
        item = { ...item, ...(request.postDataJSON() as object), version: 2 }
        return route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify(item),
        })
      }
      if (request.method() === 'GET' && url.pathname === '/api/v1/fields') {
        return route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify([
            {
              id: 'field-1',
              listId: 'list-1',
              name: 'Estimation',
              type: 'amount',
              order: 1,
              version: 1,
            },
          ]),
        })
      }
      return route.fulfill({ status: 404, contentType: 'application/json', body: '{}' })
    })

    await page.goto('/listes')
    await page.waitForTimeout(500)
    await expect(page.getByText('Tâche liée').first()).toBeVisible()
    await expect(page.getByRole('link', { name: 'Tâche liée' }).first()).toHaveAttribute(
      'href',
      /listes\?listId=list-2&item=source-task/,
    )
    await expect(page.getByText('Source archivée').first()).toBeVisible()
    await expect(page.getByText('Source indisponible').first()).toBeVisible()
    await expect(page.getByRole('link', { name: 'Autre tâche liée' })).toHaveAttribute(
      'href',
      /listes\?listId=list-2&item=source-related/,
    )
    await expect(page.getByRole('link', { name: 'Suivi du projet' })).toHaveAttribute(
      'href',
      /listes\?listId=list-1/,
    )
    for (const name of ['Tableau', 'Liste']) {
      await page.getByRole('tab', { name, exact: true }).click()
      await expect(page.getByRole('link', { name: 'Tâche liée' }).first()).toHaveAttribute(
        'href',
        /listes\?listId=list-2&item=source-task/,
      )
      await expect(
        page
          .locator('section[aria-live="polite"]')
          .getByRole('link', { name: 'Tâche liée' })
          .first(),
      ).toHaveAttribute('href', /listes\?listId=list-2&item=source-task/)
    }

    const created = await page.evaluate(async () => {
      const response = await fetch('/api/v1/lists', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: 'Liste créée', domain: 'tasks', visibility: 'private' }),
      })
      return response.json()
    })
    expect(created.name).toBe('Liste créée')
    const updated = await page.evaluate(async () => {
      const response = await fetch('/api/v1/items/item-1', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          listId: 'list-1',
          type: 'task',
          title: 'Présentation préparée',
          fields: { estimation: { type: 'amount', amount: 130000 } },
          version: 1,
        }),
      })
      return response.json()
    })
    expect(updated.title).toBe('Présentation préparée')
    expect(updated.fields.estimation.amount).toBe(130000)
    const fields = await page.evaluate(async () =>
      (await fetch('/api/v1/fields?listId=list-1')).json(),
    )
    expect(fields[0].name).toBe('Estimation')
    await page.getByRole('link', { name: 'Tâche liée' }).first().click()
    await expect(page).toHaveURL(/\/listes\?listId=list-2&item=source-task/)
  })

  test('saisit une échéance avec heure dans le panneau et le calendrier', async ({ page }) => {
    const list = {
      id: 'list-date',
      name: 'Échéances',
      domain: 'tasks',
      visibility: 'private',
      version: 1,
      statuses: [{ id: 'todo', name: 'À faire', color: 'gray', group: 'active' }],
    }
    let item = {
      id: 'item-date',
      listId: list.id,
      type: 'task',
      title: 'Vérifier une échéance',
      description: '',
      status: 'À faire',
      order: 1,
      dueAt: '2026-12-03T00:00:00Z',
      fields: {},
      version: 1,
    }
    const savedDates: string[] = []
    await page.route('**/api/**', async (route) => {
      const request = route.request()
      const url = new URL(request.url())
      if (!url.pathname.startsWith('/api/')) return route.continue()
      if (request.method() === 'POST' && url.pathname === '/api/auth/refresh') {
        return route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: '{"accessToken":"e2e"}',
        })
      }
      if (url.pathname === '/api/auth/session') {
        return route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify({ authenticated: true, email: 'e2e@girdra.test', name: 'E2E' }),
        })
      }
      if (
        request.method() === 'GET' &&
        [
          '/api/v1/spaces',
          '/api/v1/folders',
          '/api/v1/saved-views',
          '/api/v1/dashboards',
          '/api/v1/fields',
          '/api/v1/task-types',
          '/api/v1/options',
        ].includes(url.pathname)
      ) {
        return route.fulfill({ status: 200, contentType: 'application/json', body: '[]' })
      }
      if (request.method() === 'GET' && url.pathname === '/api/v1/lists') {
        return route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify([list]),
        })
      }
      if (request.method() === 'GET' && url.pathname === '/api/v1/items') {
        return route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify([item]),
        })
      }
      if (request.method() === 'GET' && url.pathname === '/api/v1/items/item-date') {
        return route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify(item),
        })
      }
      if (request.method() === 'PUT' && url.pathname === '/api/v1/items/item-date') {
        const body = request.postDataJSON() as { dueAt?: string }
        if (body.dueAt) savedDates.push(body.dueAt)
        item = { ...item, ...body, version: item.version + 1 }
        return route.fulfill({
          status: 200,
          contentType: 'application/json',
          body: JSON.stringify(item),
        })
      }
      return route.fulfill({ status: 200, contentType: 'application/json', body: '[]' })
    })

    await page.goto('/listes?listId=list-date&item=item-date')
    await expect(page.getByRole('heading', { name: 'Détail de l’élément' })).toBeVisible()
    const dateInput = page.getByRole('textbox', { name: 'Échéance', exact: true })
    await expect(dateInput).toBeVisible()
    expect((await dateInput.boundingBox())?.width).toBeGreaterThan(120)
    await page.getByRole('button', { name: 'Ouvrir le calendrier : Échéance', exact: true }).click()
    await page.getByRole('button', { name: 'jeudi 3 décembre 2026', exact: true }).click()
    const timeInput = page.getByRole('textbox', { name: 'Heure de l’échéance', exact: true })
    await timeInput.fill('14:45')
    await timeInput.blur()
    const expectedUTC = await page.evaluate(() => new Date('2026-12-03T14:45').toISOString())
    await expect.poll(() => savedDates.at(-1)).toBe(expectedUTC)
    await expect(page.getByRole('heading', { name: 'Détail de l’élément' })).toBeVisible()

    await page.getByRole('button', { name: 'Ouvrir le calendrier : Échéance', exact: true }).click()
    await page.getByRole('button', { name: 'Demain' }).click()
    await expect.poll(() => savedDates.length).toBeGreaterThan(1)
  })

  test('les listes de tâches n’appellent pas les read models financiers hors scope', async ({
    page,
  }) => {
    let financialFlowRequests = 0
    await mockApp(page)
    await page.route('**/api/v1/financial-flows', async (route) => {
      financialFlowRequests++
      return route.fulfill({ status: 200, contentType: 'application/json', body: '[]' })
    })

    await page.goto('/listes?listId=list-1')

    await expect(page.getByRole('heading', { name: 'Maison', level: 1 })).toBeVisible()
    expect(financialFlowRequests).toBe(0)
  })

  test('archive et conflit sont exposés par le cycle API mobile', async ({ page }) => {
    await page.route('**/api/auth/refresh', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: '{"accessToken":"e2e"}',
      })
    })
    await page.route('**/api/auth/session', async (route) => {
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify({ authenticated: true, email: 'e2e@girdra.test', name: 'E2E' }),
      })
    })
    await page.route('**/api/v1/lists', async (route) => {
      await route.fulfill({ status: 200, contentType: 'application/json', body: '[]' })
    })
    await page.route('**/api/v1/items/item-1/archive', async (route) => {
      await route.fulfill({
        status: 409,
        contentType: 'application/json',
        body: JSON.stringify({ detail: 'conflit de version' }),
      })
    })
    await page.goto('/')
    await page.waitForTimeout(500)
    const status = await page.evaluate(async () => {
      const response = await fetch('/api/v1/items/item-1/archive', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: '{"version":1}',
      })
      return response.status
    })
    expect(status).toBe(409)
  })

  test('ajoute, filtre, enregistre et protège une vue depuis la barre de vues', async ({
    page,
  }) => {
    const list = {
      id: 'list-1',
      ownerId: 'e2e@girdra.test',
      name: 'Projets prioritaires',
      description: '',
      domain: 'tasks',
      icon: '',
      color: '',
      visibility: 'private',
      version: 1,
      createdAt: now,
      updatedAt: now,
    }
    const item = (id: string, title: string, status: string, order: number) => ({
      id,
      listId: 'list-1',
      ownerId: 'e2e@girdra.test',
      type: 'task',
      title,
      description: '',
      status,
      order,
      version: 1,
      ...(status === 'Terminé'
        ? { completedAt: new Date(Date.now() - 5 * 24 * 60 * 60 * 1000).toISOString() }
        : {}),
      createdAt: now,
      updatedAt: now,
    })
    const items = [
      item('i1', 'Préparer un dossier', 'À faire', 1),
      item('i2', 'Relire une note', 'Terminé', 2),
    ]
    let views: Array<Record<string, unknown>> = []
    const writes: Array<{ method: string; body: Record<string, unknown> }> = []
    const reply = (route: Route, body: unknown, status = 200) =>
      route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) })
    await page.route('**/api/**', async (route) => {
      const request = route.request()
      const url = new URL(request.url())
      const method = request.method()
      if (!url.pathname.startsWith('/api/')) return route.continue()
      if (url.pathname === '/api/auth/refresh') return reply(route, { accessToken: 'e2e' })
      if (url.pathname === '/api/auth/session')
        return reply(route, { authenticated: true, email: 'e2e@girdra.test', name: 'E2E' })
      if (url.pathname === '/api/v1/lists') return reply(route, [list])
      if (url.pathname === '/api/v1/items') return reply(route, items)
      if (url.pathname === '/api/v1/fields') return reply(route, [])
      if (url.pathname === '/api/v1/dashboards') return reply(route, [])
      if (url.pathname === '/api/v1/saved-views' && method === 'GET') return reply(route, views)
      if (url.pathname === '/api/v1/saved-views/ensure-standard' && method === 'POST') {
        const { listId } = request.postDataJSON() as { listId: string }
        const definitions = [
          { kind: 'list', name: 'Liste', groupBy: 'status' },
          { kind: 'board', name: 'Board', groupBy: 'status' },
          { kind: 'table', name: 'Tableau', groupBy: '' },
        ]
        for (const [order, standard] of definitions.entries()) {
          const id = `house:install:${listId}:${standard.kind}`
          if (views.some((view) => view.id === id)) continue
          views = [
            ...views,
            {
              id,
              ownerId: 'e2e@girdra.test',
              name: standard.name,
              domain: 'follow_up_list',
              filters: {},
              sort: '',
              groupBy: standard.groupBy,
              density: 'confortable',
              pinned: true,
              default: standard.kind === 'list' && !views.some((view) => view.default),
              order: order + 1,
              version: 1,
              location: { level: 'list', id: listId },
              configuration: {
                kind: standard.kind,
                listIds: [listId],
                columns: [{ field: 'title' }, { field: 'status' }, { field: 'type' }],
                filters: [],
                sorts: [],
                groupBy: standard.groupBy || undefined,
                density: 'comfortable',
              },
            },
          ]
        }
        return reply(route, views)
      }
      if (url.pathname === '/api/v1/saved-views' && method === 'POST') {
        const body = request.postDataJSON() as Record<string, unknown>
        writes.push({ method, body })
        const created = {
          ...body,
          id: typeof body.id === 'string' ? body.id : `view-${views.length + 1}`,
          ownerId: 'e2e@girdra.test',
          version: 1,
        }
        views = [...views, created]
        return reply(route, created)
      }
      const match = url.pathname.match(/^\/api\/v1\/saved-views\/([^/]+)$/)
      if (match && method === 'PUT') {
        const body = request.postDataJSON() as Record<string, unknown>
        writes.push({ method, body })
        const updated = {
          ...body,
          id: match[1],
          ownerId: 'e2e@girdra.test',
          version: Number(body.version) + 1,
        }
        views = views.map((view) => (view.id === match[1] ? updated : view))
        return reply(route, updated)
      }
      return reply(route, [])
    })
    const pageErrors: string[] = []
    page.on('pageerror', (error) => pageErrors.push(error.message))

    await page.goto('/listes?listId=list-1')
    const tabs = page.getByRole('tablist', { name: 'Vues de la liste' })
    await expect(tabs.getByRole('tab')).toHaveText(['Liste', 'Board', 'Tableau'])
    await expect(tabs.getByRole('tab', { name: 'Liste' })).toHaveAttribute('aria-selected', 'true')
    expect(
      await tabs.evaluate((element) => [
        getComputedStyle(element).overflowX,
        getComputedStyle(element).overflowY,
      ]),
    ).toEqual(['auto', 'hidden'])
    for (const name of ['Liste', 'Board', 'Tableau']) {
      await tabs.getByRole('tab', { name }).click()
      await expect(page.getByRole('button', { name: `Actions de la vue ${name}` })).toBeVisible()
      // Le regroupement n'a d'effet que dans la Liste : il n'est proposé que là.
      if (name === 'Liste')
        await expect(page.getByRole('button', { name: 'Grouper : Statut' })).toBeVisible()
      else await expect(page.getByRole('button', { name: /^Grouper/ })).toHaveCount(0)
    }
    await tabs.getByRole('tab', { name: 'Liste' }).click()

    // Navigation au clavier entre les onglets.
    await tabs.getByRole('tab', { name: 'Liste' }).focus()
    await page.keyboard.press('ArrowRight')
    await expect(tabs.getByRole('tab', { name: 'Board' })).toHaveAttribute('aria-selected', 'true')
    await page.keyboard.press('ArrowRight')
    await expect(tabs.getByRole('tab', { name: 'Tableau' })).toHaveAttribute(
      'aria-selected',
      'true',
    )
    // Vue standard : l'adresse garde seulement son type (`view=table`).
    await expect(page).toHaveURL(/view=table(&|$)/)

    // « + Vue » : ajoute une vue Tableau épinglée.
    await page.getByRole('button', { name: 'Vue', exact: true }).click()
    const dialog = page.getByRole('dialog', { name: 'Ajouter une vue' })
    await dialog.getByText('Tableau', { exact: true }).click()
    await dialog.getByLabel('Nom de la vue').fill('À faire')
    await dialog.getByRole('button', { name: 'Ajouter la vue' }).click()
    await expect(tabs.getByRole('tab', { name: 'À faire' })).toHaveAttribute(
      'aria-selected',
      'true',
    )
    expect(writes.find(({ body }) => body.name === 'À faire')!.body).toMatchObject({
      name: 'À faire',
      pinned: true,
      location: { level: 'list', id: 'list-1' },
      configuration: { kind: 'table', listIds: ['list-1'] },
    })

    // Filtre par statut : modification non enregistrée puis enregistrement. Une ligne de tableau
    // (ou une carte sur téléphone) = un menu « Actions de … ».
    const itemMenus = () => page.getByRole('button', { name: /^Actions de (?!la vue)/ })
    await expect(itemMenus()).toHaveCount(2)
    await page.getByRole('heading', { name: 'Projets prioritaires', level: 1 }).click()
    await page.keyboard.press('ArrowDown')
    const itemDetail = page.getByLabel('Détail de l’élément')
    await expect(itemDetail).toContainText('Préparer un dossier')
    const listSearch = page.getByLabel('Rechercher dans la vue')
    await listSearch.fill('introuvable')
    await expect(listSearch).toHaveValue('introuvable')
    await expect(itemMenus()).toHaveCount(0)
    await expect(itemDetail).toContainText('Préparer un dossier')
    await listSearch.fill('')
    await expect(itemMenus()).toHaveCount(2)
    await page.getByRole('heading', { name: 'Projets prioritaires', level: 1 }).click()
    await page.keyboard.press('ArrowDown')
    await expect(itemDetail).toContainText('Relire une note')
    await page.getByRole('button', { name: /^Filtrer/ }).click()
    await page.getByRole('button', { name: 'Ajouter un filtre' }).click()
    await page.getByRole('combobox', { name: 'Champ du filtre 1' }).click()
    await page.getByRole('option', { name: 'Statut', exact: true }).click()
    await page.getByRole('checkbox', { name: 'À faire' }).click()
    await expect(itemMenus()).toHaveCount(1)
    await expect(page.getByText('Vue modifiée')).toBeVisible()
    await page.keyboard.press('Escape')
    await page.getByRole('button', { name: 'Enregistrer', exact: true }).click()
    await expect(page.getByText('Vue modifiée')).toBeHidden()
    expect(writes.find(({ method }) => method === 'PUT')).toMatchObject({
      method: 'PUT',
      body: {
        version: 1,
        configuration: { filters: [{ field: 'status', operator: 'in', values: ['À faire'] }] },
      },
    })

    // Le filtre d’achèvement utilise la date source et se conserve avec la vue.
    await page.getByRole('button', { name: /^Filtrer/ }).click()
    await page.getByRole('combobox', { name: 'Champ du filtre 1' }).click()
    await page.getByRole('option', { name: 'Date d’achèvement', exact: true }).click()
    await page.getByRole('combobox', { name: 'Opérateur du filtre 1' }).click()
    await page.getByRole('option', { name: 'il y a plus de jours que', exact: true }).click()
    await page.getByRole('spinbutton', { name: 'Valeur du filtre 1' }).fill('3')
    await expect(itemMenus()).toHaveCount(1)
    await page.keyboard.press('Escape')
    await page.getByRole('button', { name: 'Enregistrer', exact: true }).click()
    expect(writes.filter(({ method }) => method === 'PUT').at(-1)?.body).toMatchObject({
      configuration: {
        filters: [{ field: 'completedAt', operator: 'older-than-days', values: ['3'] }],
      },
    })

    // Le rechargement conserve la vue et son filtre.
    await page.reload()
    await expect(tabs.getByRole('tab', { name: 'À faire' })).toHaveAttribute(
      'aria-selected',
      'true',
    )
    await expect(itemMenus()).toHaveCount(1)

    const downloadPromise = page.waitForEvent('download')
    await page.getByRole('button', { name: 'Actions de la vue À faire' }).click()
    await page.getByRole('menuitem', { name: 'Exporter la vue en CSV' }).click()
    const download = await downloadPromise
    expect(download.suggestedFilename()).toBe('projets-prioritaires-a-faire.csv')

    // Protection : l'enregistrement direct disparaît au profit d'une nouvelle vue.
    await page.getByRole('button', { name: 'Actions de la vue À faire' }).click()
    await page.getByRole('menuitem', { name: 'Protéger la vue' }).click()
    await expect(tabs.getByLabel('Vue protégée')).toBeVisible()
    await page.getByRole('button', { name: 'Trier', exact: true }).click()
    await page.getByRole('button', { name: 'Ajouter un tri' }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('button', { name: 'Enregistrer', exact: true })).toBeHidden()
    await expect(page.getByRole('button', { name: 'Enregistrer comme nouvelle vue' })).toBeVisible()

    expect(pageErrors).toEqual([])
  })

  test('déplace des cartes du Board à la souris et au clavier, puis ajoute un champ', async ({
    page,
    isMobile,
  }) => {
    const statuses = [
      { id: 's1', name: 'À faire', color: 'gray', group: 'active' },
      { id: 's2', name: 'En cours', color: 'blue', group: 'active' },
      { id: 's3', name: 'Terminé', color: 'green', group: 'done' },
    ]
    const list = {
      id: 'list-1',
      ownerId: 'e2e@girdra.test',
      name: 'Rénovation',
      description: '',
      domain: 'follow_up_list',
      icon: '',
      color: '',
      visibility: 'private',
      statuses,
      version: 1,
      createdAt: now,
      updatedAt: now,
    }
    let items: Array<Record<string, unknown>> = [
      ['i1', 'Peinture', 'À faire', 1024],
      ['i2', 'Parquet', 'À faire', 2048],
      ['i3', 'Plinthes', 'En cours', 1024],
    ].map(([id, title, status, order]) => ({
      id,
      listId: 'list-1',
      ownerId: 'e2e@girdra.test',
      type: 'task',
      title,
      description: '',
      status,
      order,
      version: 1,
      createdAt: now,
      updatedAt: now,
    }))
    let fields: Array<Record<string, unknown>> = []
    const writes: Array<Record<string, unknown>> = []
    const reply = (route: Route, body: unknown, status = 200) =>
      route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) })
    await page.route('**/api/**', async (route) => {
      const request = route.request()
      const url = new URL(request.url())
      const method = request.method()
      if (!url.pathname.startsWith('/api/')) return route.continue()
      if (url.pathname === '/api/auth/refresh') return reply(route, { accessToken: 'e2e' })
      if (url.pathname === '/api/auth/session')
        return reply(route, { authenticated: true, email: 'e2e@girdra.test', name: 'E2E' })
      if (url.pathname === '/api/v1/lists') return reply(route, [list])
      if (url.pathname === '/api/v1/items') return reply(route, items)
      if (url.pathname === '/api/v1/items/bulk-update' && method === 'POST') {
        const body = request.postDataJSON() as {
          items: Array<{ id: string; version: number; order?: number }>
          changes: Record<string, unknown>
        }
        const results = body.items.map((target) => {
          const current = items.find((entry) => entry.id === target.id)!
          const saved = {
            ...current,
            ...body.changes,
            ...(target.order !== undefined ? { order: target.order } : {}),
            version: current.version + 1,
            completedAt: body.changes.status === 'Terminé' ? now : null,
          }
          writes.push({
            id: target.id,
            ...body.changes,
            order: saved.order,
            version: target.version,
            completedAt: saved.completedAt,
          })
          items = items.map((entry) => (entry.id === target.id ? saved : entry))
          return {
            id: saved.id,
            version: saved.version,
            order: saved.order,
            completedAt: saved.completedAt,
          }
        })
        return reply(route, { items: results })
      }
      const item = url.pathname.match(/^\/api\/v1\/items\/([^/]+)$/)
      if (item && method === 'PUT') {
        const body = request.postDataJSON() as Record<string, unknown>
        writes.push({ id: item[1], ...body })
        const saved = { ...body, id: item[1], version: Number(body.version) + 1 }
        items = items.map((entry) => (entry.id === item[1] ? { ...entry, ...saved } : entry))
        return reply(
          route,
          items.find((entry) => entry.id === item[1]),
        )
      }
      if (url.pathname === '/api/v1/fields' && method === 'GET') return reply(route, fields)
      if (url.pathname === '/api/v1/fields' && method === 'POST') {
        const body = request.postDataJSON() as Record<string, unknown>
        const created = { ...body, id: 'f1', listId: 'list-1', version: 1 }
        fields = [created]
        return reply(route, created)
      }
      if (url.pathname === '/api/v1/saved-views' && method === 'GET') return reply(route, [])
      return reply(route, [])
    })
    const pageErrors: string[] = []
    page.on('pageerror', (error) => pageErrors.push(error.message))

    await page.goto('/listes?listId=list-1')
    await page.getByRole('tab', { name: 'Board' }).click()
    const column = (name: string) => page.getByRole('region', { name: `Colonne ${name}` })
    await expect(column('À faire').locator('[data-dnd-id]')).toHaveCount(2)

    // Glisser à la souris : une carte vers une autre colonne, y compris sous les cartes.
    const card = column('À faire').locator('[data-dnd-id="i1"]')
    const target = column('Terminé')
    const from = (await card.boundingBox())!
    const viewport = page.viewportSize()!
    await page.mouse.move(from.x + 30, from.y + 12)
    await page.mouse.down()
    await page.mouse.move(from.x + 60, from.y + 30, { steps: 4 })
    // Sur un écran étroit le board défile seul quand le pointeur reste au bord.
    await page.mouse.move(viewport.width - 6, from.y + 30, { steps: 4 })
    await expect
      .poll(async () => {
        const box = (await target.boundingBox())!
        return box.x + box.width / 2 < viewport.width - 60
      })
      .toBe(true)
    const to = (await target.boundingBox())!
    await page.mouse.move(
      to.x + to.width / 2,
      Math.min(to.y + to.height - 20, viewport.height - 80),
      { steps: 8 },
    )
    await page.mouse.up()
    await expect(column('Terminé').locator('[data-dnd-id="i1"]')).toBeVisible()
    await expect.poll(() => writes.length).toBe(1)
    expect(writes[0]).toMatchObject({ id: 'i1', status: 'Terminé', version: 1 })
    expect(writes[0]!.completedAt).toEqual(expect.any(String))

    // Au clavier : saisir, flèche droite, déposer.
    const peinture = column('En cours').locator('[data-dnd-id="i3"]')
    await peinture.focus()
    await page.keyboard.press('Space')
    await page.keyboard.press('ArrowRight')
    await page.keyboard.press('Space')
    await expect(column('Terminé').locator('[data-dnd-id="i3"]')).toBeVisible()
    await expect.poll(() => writes.length).toBe(2)
    expect(writes[1]).toMatchObject({ id: 'i3', status: 'Terminé' })

    // Alternative sans glisser : le menu d'actions de la carte, sous-menu « Déplacer vers la colonne ».
    await page.getByRole('button', { name: 'Actions de Parquet' }).click()
    await page.getByRole('menuitem', { name: /Déplacer vers la colonne/ }).focus()
    await page.keyboard.press('ArrowRight')
    await page.getByRole('menuitemcheckbox', { name: 'En cours' }).click()
    await expect(column('En cours').locator('[data-dnd-id="i2"]')).toBeVisible()

    // Sur téléphone le tableau devient des cartes (voir e2e/mobile.spec.ts) : pas de colonnes à éditer.
    if (isMobile) {
      expect(pageErrors).toEqual([])
      return
    }

    // Champ ajoutable depuis la vue tableau, puis saisie en place.
    await page.getByRole('tab', { name: 'Tableau' }).click()
    await page.getByRole('button', { name: 'Ajouter un champ' }).click()
    await page.getByLabel('Nom du champ').fill('Budget')
    await selectDropdown(page.getByLabel('Type', { exact: true }), 'amount')
    await page.getByRole('button', { name: 'Créer le champ' }).click()
    await expect(page.getByRole('columnheader', { name: 'Budget' })).toBeVisible()
    await page.getByRole('button', { name: /Budget de Peinture/ }).click()
    await page.getByLabel('Budget de Peinture', { exact: true }).fill('1250,5')
    await page.keyboard.press('Enter')
    await expect.poll(() => writes.length).toBe(4)
    expect(writes[3]).toMatchObject({
      id: 'i1',
      fields: { f1: { type: 'amount', amount: 125050 } },
    })
    expect(pageErrors).toEqual([])
  })

  test('le bouton + du Board fusionne l’écho live de création sans doublon ni PR historique', async ({
    page,
  }) => {
    const statuses = [
      { id: 'todo', name: 'À faire', color: 'gray', group: 'active' },
      { id: 'doing', name: 'En cours', color: 'blue', group: 'active' },
      { id: 'done', name: 'Terminé', color: 'green', group: 'done' },
    ]
    const list = {
      id: 'list-1',
      ownerId: 'e2e@girdra.test',
      name: 'Girdra',
      description: '',
      domain: 'follow_up_list',
      icon: '',
      color: '',
      visibility: 'private',
      statuses,
      version: 1,
      createdAt: now,
      updatedAt: now,
    }
    const existing = {
      id: 'existing',
      listId: 'list-1',
      ownerId: 'e2e@girdra.test',
      publicId: 'HS-100',
      type: 'task',
      title: 'Carte existante',
      description: '',
      status: 'À faire',
      order: 1024,
      version: 1,
      createdAt: now,
      updatedAt: now,
    }
    let items: Array<Record<string, unknown>> = [existing]
    let statusUpdateCalls = 0
    let newItemPullRequestsLoaded = false
    const replies = (route: Route, body: unknown, status = 200) =>
      route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) })

    await page.route('**/api/**', async (route) => {
      const request = route.request()
      const url = new URL(request.url())
      const method = request.method()
      if (!url.pathname.startsWith('/api/')) return route.continue()
      if (url.pathname === '/api/auth/refresh') return replies(route, { accessToken: 'e2e' })
      if (url.pathname === '/api/auth/session')
        return replies(route, { authenticated: true, email: 'e2e@girdra.test', name: 'E2E' })
      if (url.pathname === '/api/v1/lists') return replies(route, [list])
      if (url.pathname === '/api/v1/items' && method === 'GET') return replies(route, items)
      if (url.pathname === '/api/v1/items/pull-requests/batch' && method === 'POST') {
        const body = request.postDataJSON() as { listId: string; publicIds: string[] }
        expect(body.listId).toBe('list-1')
        if (body.publicIds.includes('HS-737')) {
          // Reproduce the delayed badge fetch from production after a card is created.
          await new Promise((resolve) => setTimeout(resolve, 650))
          newItemPullRequestsLoaded = true
        }
        return replies(
          route,
          body.publicIds.map((publicId) => ({ publicId, pullRequests: [] })),
        )
      }
      if (url.pathname === '/api/v1/items' && method === 'POST') {
        const body = request.postDataJSON() as { title: string; type: string }
        const created = {
          id: 'created',
          listId: 'list-1',
          ownerId: 'e2e@girdra.test',
          publicId: 'HS-737',
          type: body.type,
          title: body.title,
          description: '',
          status: 'À faire',
          order: 2048,
          version: 1,
          createdAt: now,
          updatedAt: now,
        }
        items = [...items, created]
        await page.evaluate((item) => {
          window.dispatchEvent(
            new CustomEvent('girdra:live-update', {
              detail: { resource: 'item', listId: item.listId, itemId: item.id, version: 1 },
            }),
          )
        }, created)
        return replies(route, created)
      }
      if (url.pathname === '/api/v1/items/created' && method === 'PUT') {
        statusUpdateCalls++
        const body = request.postDataJSON() as Record<string, unknown>
        const saved = { ...items.find((item) => item.id === 'created'), ...body, version: 2 }
        items = items.map((item) => (item.id === 'created' ? saved : item))
        return replies(route, saved)
      }
      if (url.pathname === '/api/v1/items/bulk-update' && method === 'POST') {
        const body = request.postDataJSON() as {
          items: Array<{ id: string; order: number }>
        }
        const updated = body.items.map((target) => {
          const current = items.find((item) => item.id === target.id)!
          const saved = { ...current, order: target.order, version: Number(current.version) + 1 }
          items = items.map((item) => (item.id === target.id ? saved : item))
          return {
            id: saved.id,
            version: saved.version,
            order: saved.order,
            completedAt: null,
          }
        })
        return replies(route, { items: updated })
      }
      if (url.pathname === '/api/v1/fields') return replies(route, [])
      if (url.pathname === '/api/v1/saved-views') return replies(route, [])
      return replies(route, [])
    })
    const pageErrors: string[] = []
    page.on('pageerror', (error) => pageErrors.push(error.message))

    await page.goto('/listes?listId=list-1')
    await page.getByRole('tab', { name: 'Board' }).click()
    const column = page.getByRole('region', { name: 'Colonne À faire' })
    await page.getByRole('button', { name: 'Ajouter en haut dans À faire' }).click()
    await page
      .getByRole('textbox', { name: 'Titre du nouvel élément dans À faire' })
      .fill('Nouvelle carte')
    await page.keyboard.press('Enter')

    const createdCard = column.locator('[data-dnd-id="created"]')
    await expect(createdCard).toBeVisible()
    await expect(column.locator('[data-dnd-id="created"]')).toHaveCount(1)
    await expect(column.locator('[data-dnd-id]').first()).toHaveAttribute('data-dnd-id', 'created')
    await expect(createdCard).toContainText('Nouvelle carte')
    await expect.poll(() => newItemPullRequestsLoaded).toBe(true)
    await expect(createdCard.locator('ul[aria-label^="Pull Requests liées"]')).toHaveCount(0)
    expect(statusUpdateCalls).toBe(0)
    expect(items.find((item) => item.id === 'created')?.version).toBe(2)
    expect(pageErrors).toEqual([])
  })

  test('crée, modifie, déplace et archive espaces, dossiers et listes depuis l’arbre', async ({
    page,
  }) => {
    type Doc = Record<string, unknown>
    let spaces: Doc[] = [
      {
        id: 'home',
        ownerId: 'o',
        name: 'Maison',
        description: '',
        icon: 'home',
        color: '',
        order: 1,
        version: 1,
      },
    ]
    let folders: Doc[] = [
      {
        id: 'achats',
        ownerId: 'o',
        spaceId: 'home',
        name: 'Achats et devis',
        icon: '',
        color: '',
        order: 1,
        version: 1,
      },
    ]
    let lists: Doc[] = [
      {
        id: 'l-achats',
        ownerId: 'o',
        name: 'Achats',
        description: '',
        domain: 'purchases',
        icon: '',
        color: '',
        visibility: 'private',
        commands: [],
        spaceId: 'home',
        folderId: 'achats',
        order: 1,
        version: 1,
        createdAt: now,
        updatedAt: now,
      },
    ]
    let counter = 0
    const reply = (route: Route, body: unknown, status = 200) =>
      route.fulfill({ status, contentType: 'application/json', body: JSON.stringify(body) })
    const replace = (docs: Doc[], doc: Doc) =>
      docs.map((entry) => (entry.id === doc.id ? doc : entry))
    await page.route('**/api/**', async (route) => {
      const request = route.request()
      const url = new URL(request.url())
      const method = request.method()
      if (!url.pathname.startsWith('/api/')) return route.continue()
      if (url.pathname === '/api/auth/refresh') return reply(route, { accessToken: 'e2e' })
      if (url.pathname === '/api/auth/session')
        return reply(route, { authenticated: true, email: 'e2e@girdra.test', name: 'E2E' })
      const body = (method === 'POST' || method === 'PUT' ? request.postDataJSON() : {}) as Doc
      if (url.pathname === '/api/v1/spaces' && method === 'GET') return reply(route, spaces)
      if (url.pathname === '/api/v1/spaces' && method === 'POST') {
        const created = { ...body, id: `space-${++counter}`, ownerId: 'o', version: 1 }
        spaces = [...spaces, created]
        return reply(route, created)
      }
      if (url.pathname === '/api/v1/folders' && method === 'GET') return reply(route, folders)
      if (url.pathname === '/api/v1/folders' && method === 'POST') {
        const created = { ...body, id: `folder-${++counter}`, ownerId: 'o', version: 1 }
        folders = [...folders, created]
        return reply(route, created)
      }
      if (url.pathname === '/api/v1/lists' && method === 'GET') return reply(route, lists)
      if (url.pathname === '/api/v1/lists' && method === 'POST') {
        const created = {
          ...body,
          id: `list-${++counter}`,
          ownerId: 'o',
          domain: 'follow_up_list',
          visibility: 'private',
          commands: [],
          description: '',
          version: 1,
          createdAt: now,
          updatedAt: now,
        }
        lists = [...lists, created]
        return reply(route, created)
      }
      const listMove = url.pathname.match(/^\/api\/v1\/lists\/([^/]+)\/move$/)
      if (listMove && method === 'POST') {
        const current = lists.find((entry) => entry.id === listMove[1])!
        const moved = {
          ...current,
          spaceId: body.spaceId,
          folderId: body.folderId ?? '',
          order: body.order,
          version: Number(current.version) + 1,
        }
        lists = replace(lists, moved)
        return reply(route, moved)
      }
      const folderMove = url.pathname.match(/^\/api\/v1\/folders\/([^/]+)\/move$/)
      if (folderMove && method === 'POST') {
        const current = folders.find((entry) => entry.id === folderMove[1])!
        const moved = {
          ...current,
          spaceId: body.spaceId,
          order: body.order,
          version: Number(current.version) + 1,
        }
        folders = replace(folders, moved)
        lists = lists.map((entry, index) =>
          entry.folderId === moved.id
            ? {
                ...entry,
                spaceId: moved.spaceId,
                order: index + 1,
                version: Number(entry.version) + 1,
              }
            : entry,
        )
        return reply(route, moved)
      }
      const listPut = url.pathname.match(/^\/api\/v1\/lists\/([^/]+)$/)
      if (listPut && method === 'PUT') {
        const current = lists.find((entry) => entry.id === listPut[1])!
        const saved = { ...current, ...body, version: Number(current.version) + 1 }
        lists = replace(lists, saved)
        return reply(route, saved)
      }
      const archive = url.pathname.match(/^\/api\/v1\/(spaces|folders|lists)\/([^/]+)\/archive$/)
      if (archive && method === 'POST') {
        if (archive[1] === 'lists') {
          lists = lists.filter((entry) => entry.id !== archive[2])
          return reply(route, {})
        }
        const values = archive[1] === 'spaces' ? spaces : folders
        const current = values.find((entry) => entry.id === archive[2])!
        const archived = { ...current, archivedAt: now, version: Number(current.version) + 1 }
        if (archive[1] === 'spaces') spaces = replace(spaces, archived)
        else folders = replace(folders, archived)
        return reply(route, archived)
      }
      if (url.pathname === '/api/v1/items') return reply(route, [])
      return reply(route, [])
    })
    const pageErrors: string[] = []
    page.on('pageerror', (error) => pageErrors.push(error.message))
    // The breadcrumb is a desktop affordance; on a phone the title alone is shown.
    const expectCrumbs = async (crumbs: string) => {
      if ((page.viewportSize()?.width ?? 1280) >= 640)
        await expect(page.getByRole('navigation', { name: 'Fil d’Ariane' })).toContainText(crumbs)
    }

    await page.goto('/listes?listId=l-achats')
    const tree = page.getByRole('tree', { name: 'Espaces, dossiers et listes' })
    // On a phone the tree lives in a drawer that closes after each navigation.
    const showTree = async () => {
      if ((page.viewportSize()?.width ?? 1280) >= 1024) return
      const drawer = page.getByRole('dialog', { name: 'Menu principal' })
      // Sélecteur hors rôles : une fenêtre ouverte au-dessus masque le tiroir aux lecteurs d'écran.
      if ((await page.locator('[data-slot="sheet-content"]').count()) === 0)
        await page.getByRole('button', { name: 'Ouvrir le menu' }).click()
      await expect(drawer).toBeVisible()
      // Wait for the slide-in transition to end before interacting.
      await expect.poll(async () => (await tree.boundingBox())?.x ?? -1).toBeGreaterThanOrEqual(0)
    }
    // Le tiroir est modal : le reste de la page est masqué tant qu'il est ouvert.
    const hideTree = async () => {
      if ((page.viewportSize()?.width ?? 1280) >= 1024) return
      const drawer = page.getByRole('dialog', { name: 'Menu principal' })
      if ((await page.locator('[data-slot="sheet-content"]').count()) > 0) {
        await expect(drawer).toBeVisible()
        await page.keyboard.press('Escape')
      }
      await expect(page.locator('[data-slot="sheet-content"]')).toHaveCount(0)
    }
    // The initial navigation closes the drawer once it settles: open it only afterwards.
    await expect(page.getByRole('heading', { name: 'Achats', level: 1, exact: true })).toBeVisible()
    await showTree()
    await expect(tree.getByRole('treeitem', { name: 'Maison' })).toHaveAttribute(
      'aria-expanded',
      'true',
    )
    await expect(tree.getByRole('treeitem', { name: 'Achats', exact: true })).toHaveAttribute(
      'aria-current',
      'page',
    )
    await hideTree()
    await expect(page.getByRole('heading', { name: 'Achats', level: 1, exact: true })).toBeVisible()
    await expectCrumbs('Maison/Achats et devis')

    // Nouvel espace « Dev Hello asso ».
    await showTree()
    await page.getByRole('button', { name: 'Nouvel espace' }).click()
    const dialog = page.getByRole('dialog', { name: 'Nouvel espace' })
    await expect(dialog.getByLabel('Nom de l’espace')).toBeFocused()
    await dialog.getByLabel('Nom de l’espace').fill('Dev Hello asso')
    await dialog.getByLabel('Code').check({ force: true })
    await dialog.getByLabel('Bleu').check({ force: true })
    await dialog.getByRole('button', { name: 'Créer' }).click()
    await expect(tree.getByRole('treeitem', { name: 'Dev Hello asso' })).toBeVisible()

    // Nouveau dossier puis nouvelle liste dedans ; la liste s'ouvre avec son fil d'Ariane.
    await showTree()
    await page.getByRole('button', { name: 'Ajouter dans Dev Hello asso' }).click()
    await page.getByRole('menuitem', { name: 'Nouveau dossier' }).click()
    const folderDialog = page.getByRole('dialog', { name: 'Nouveau dossier' })
    await expect(folderDialog).toContainText('Dans Dev Hello asso')
    await folderDialog.getByLabel('Nom du dossier').fill('Sprints')
    await folderDialog.getByRole('button', { name: 'Créer' }).click()
    await expect(tree.getByRole('treeitem', { name: 'Sprints' })).toBeVisible()
    await showTree()
    await page.getByRole('button', { name: 'Nouvelle liste dans Sprints' }).click()
    await page.getByLabel('Nom de la liste').fill('Backlog')
    await page.getByRole('button', { name: 'Créer' }).click()
    await expect(
      page.getByRole('heading', { name: 'Backlog', level: 1, exact: true }),
    ).toBeVisible()
    await expectCrumbs('Dev Hello asso/Sprints')
    // Adresse lisible : slug proposé à chaque niveau depuis le nom.
    await expect(page).toHaveURL(/\/espaces\/dev-hello-asso\/sprints\/backlog\?view=list$/)
    await showTree()
    await expect(tree.getByRole('treeitem', { name: 'Backlog' })).toHaveAttribute(
      'aria-current',
      'page',
    )
    await tree
      .getByRole('treeitem', { name: 'Sprints' })
      .dragTo(tree.getByRole('treeitem', { name: 'Maison' }))
    await expect.poll(() => folders.find((entry) => entry.name === 'Sprints')?.spaceId).toBe('home')
    await expect.poll(() => lists.find((entry) => entry.name === 'Backlog')?.spaceId).toBe('home')
    await expectCrumbs('Maison/Sprints')
    // Après le déplacement, l'adresse suit : l'espace sans slug garde son identifiant.
    await expect(page).toHaveURL(/\/espaces\/home\/sprints\/backlog\?view=list$/)

    // Modification de la liste depuis sa page : le nom change partout.
    await hideTree()
    await page.getByRole('button', { name: 'Modifier la liste' }).click()
    await page.getByLabel('Nom de la liste').fill('Backlog produit')
    await page.getByRole('button', { name: 'Enregistrer' }).click()
    await showTree()
    await expect(tree.getByRole('treeitem', { name: 'Backlog produit' })).toBeVisible()

    // Déplacement vers un dossier de « Maison ».
    await showTree()
    await page.getByRole('button', { name: 'Actions de la liste Backlog produit' }).click()
    await page.getByRole('menuitem', { name: 'Déplacer vers…' }).click()
    await page.getByRole('dialog').getByText('Maison / Achats et devis').click()
    await page.getByRole('button', { name: 'Déplacer', exact: true }).click()
    await expect(page.getByRole('dialog', { name: /Déplacer/ })).toBeHidden()
    await hideTree()
    await expect(page.getByRole('heading', { name: 'Backlog produit', level: 1 })).toBeVisible()
    await expectCrumbs('Maison/Achats et devis')

    // Archive un dossier vide ; ses descendants ont déjà été déplacés.
    await showTree()
    await page.getByRole('button', { name: 'Actions du dossier Sprints' }).click()
    await page.getByRole('menuitem', { name: 'Archiver le dossier' }).click()
    await page.getByRole('button', { name: 'Archiver', exact: true }).click()
    await showTree()
    await expect(tree.getByRole('treeitem', { name: 'Sprints' })).toBeHidden()

    // L’archivage du dossier non vide ne cascade pas vers la liste active.
    await showTree()
    await page.getByRole('button', { name: 'Actions du dossier Achats et devis' }).click()
    await page.getByRole('menuitem', { name: 'Archiver le dossier' }).click()
    await expect(page.getByRole('dialog')).toContainText('Les éléments descendants restent actifs')
    await page.getByRole('button', { name: 'Archiver', exact: true }).click()
    await expect.poll(() => folders.find((entry) => entry.id === 'achats')?.archivedAt).toBe(now)
    expect(lists.find((entry) => entry.name === 'Backlog produit')?.archivedAt).toBeUndefined()
    await expect(tree.getByRole('treeitem', { name: 'Achats et devis' })).toBeHidden()

    expect(pageErrors).toEqual([])
  })
})
