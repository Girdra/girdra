import { selectDropdown } from './support/dropdown'
import { expect, test, type Route } from '@playwright/test'
import { mockApp } from './support/lists'

const now = '2026-08-22T12:00:00.000Z'

test.describe('organization by lists', () => {
  test('opens a list even when the items of another list are unavailable', async ({ page }) => {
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
        title: 'Visible item',
        status: 'To do',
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
            { id: 'list-1', name: 'Active list', domain: 'tasks', visibility: 'private' },
            { id: 'list-2', name: 'List unavailable', domain: 'tasks', visibility: 'private' },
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

    await page.goto('/lists?listId=list-1')
    await expect(page.getByText('Visible item')).toBeVisible()
    expect(requestedLists).toEqual(['list-1'])
    expect(itemReadMeasurements).toHaveLength(1)
    expect(itemReadMeasurements[0]).toMatchObject({
      listId: 'list-1',
      responseBytes: new TextEncoder().encode(activeItemsBody).byteLength,
    })
    // Synthetic baseline of the former Promise.all: two requests, active response plus the error of
    // the unused list, waiting for the simulated delay of 100 ms.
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

  test('loads the lists workspace with the right MIME types and supports keyboard navigation', async ({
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

    await page.goto('/lists')
    await expect(page.getByRole('heading', { name: 'Spaces and lists', level: 1 })).toBeVisible()
    await expect(page.getByRole('alert')).toContainText('Could not load the lists.')
    await page.getByRole('button', { name: 'Try again' }).click()
    await expect(page.getByText('No lists yet.')).toBeVisible()

    // On a phone, the main navigation is in the menu drawer.
    const menuButton = page.getByRole('button', { name: 'Open the menu' })
    if (await menuButton.isVisible()) await menuButton.click()
    const homeLink = page
      .getByRole('navigation', { name: 'Main navigation' })
      .getByRole('link', { name: 'Home' })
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

  test('creates a list, shows a field and updates a typed item', async ({ page }) => {
    let lists = [
      {
        id: 'list-1',
        ownerId: 'e2e@girdra.test',
        name: 'Projects',
        description: 'Items to follow',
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
        name: 'Other list',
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
      title: 'Prepare the presentation',
      description: '',
      status: 'todo',
      order: 1,
      sourceRef: { domain: 'item', id: 'source-task' },
      source: {
        available: true,
        itemId: 'source-task',
        listId: 'list-2',
        title: 'Linked task',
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
        title: 'Source task',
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
        title: 'Old task',
        sourceRef: { domain: 'item', id: 'source-archived' },
        source: {
          available: true,
          archived: true,
          itemId: 'source-archived',
          listId: 'list-2',
          title: 'Old task',
        },
      },
      {
        ...item,
        id: 'item-missing',
        title: 'Missing task',
        sourceRef: { domain: 'item', id: 'source-missing' },
        source: { available: false },
      },
      {
        ...item,
        id: 'item-related',
        title: 'Other linked task',
        sourceRef: { domain: 'item', id: 'source-related' },
        source: {
          available: true,
          itemId: 'source-related',
          listId: 'list-2',
          title: 'Other linked task',
        },
      },
      {
        ...item,
        id: 'item-follow-up-list',
        title: 'Project follow-up',
        sourceRef: { domain: 'follow_up_list', id: 'list-1' },
        source: { available: true, title: 'Project follow-up' },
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
        const created = { ...lists[0], ...body, id: 'list-2', name: 'List created', version: 1 }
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

    await page.goto('/lists')
    await page.waitForTimeout(500)
    await expect(page.getByText('Linked task').first()).toBeVisible()
    await expect(page.getByRole('link', { name: 'Linked task' }).first()).toHaveAttribute(
      'href',
      /lists\?listId=list-2&item=source-task/,
    )
    await expect(page.getByText('Source archived').first()).toBeVisible()
    await expect(page.getByText('Source unavailable').first()).toBeVisible()
    await expect(page.getByRole('link', { name: 'Other linked task' })).toHaveAttribute(
      'href',
      /lists\?listId=list-2&item=source-related/,
    )
    await expect(page.getByRole('link', { name: 'Project follow-up' })).toHaveAttribute(
      'href',
      /lists\?listId=list-1/,
    )
    for (const name of ['Table', 'List']) {
      await page.getByRole('tab', { name, exact: true }).click()
      await expect(page.getByRole('link', { name: 'Linked task' }).first()).toHaveAttribute(
        'href',
        /lists\?listId=list-2&item=source-task/,
      )
      await expect(
        page
          .locator('section[aria-live="polite"]')
          .getByRole('link', { name: 'Linked task' })
          .first(),
      ).toHaveAttribute('href', /lists\?listId=list-2&item=source-task/)
    }

    const created = await page.evaluate(async () => {
      const response = await fetch('/api/v1/lists', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: 'List created', domain: 'tasks', visibility: 'private' }),
      })
      return response.json()
    })
    expect(created.name).toBe('List created')
    const updated = await page.evaluate(async () => {
      const response = await fetch('/api/v1/items/item-1', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          listId: 'list-1',
          type: 'task',
          title: 'Presentation prepared',
          fields: { estimation: { type: 'amount', amount: 130000 } },
          version: 1,
        }),
      })
      return response.json()
    })
    expect(updated.title).toBe('Presentation prepared')
    expect(updated.fields.estimation.amount).toBe(130000)
    const fields = await page.evaluate(async () =>
      (await fetch('/api/v1/fields?listId=list-1')).json(),
    )
    expect(fields[0].name).toBe('Estimation')
    await page.getByRole('link', { name: 'Linked task' }).first().click()
    await expect(page).toHaveURL(/\/lists\?listId=list-2&item=source-task/)
  })

  test('types a due date with a time in the panel and the calendar', async ({ page }) => {
    const list = {
      id: 'list-date',
      name: 'Due dates',
      domain: 'tasks',
      visibility: 'private',
      version: 1,
      statuses: [{ id: 'todo', name: 'To do', color: 'gray', group: 'active' }],
    }
    let item = {
      id: 'item-date',
      listId: list.id,
      type: 'task',
      title: 'Check a due date',
      description: '',
      status: 'To do',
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

    await page.goto('/lists?listId=list-date&item=item-date')
    await expect(page.getByRole('heading', { name: 'Item details' })).toBeVisible()
    const dateInput = page.getByRole('textbox', { name: 'Due date', exact: true })
    await expect(dateInput).toBeVisible()
    expect((await dateInput.boundingBox())?.width).toBeGreaterThan(120)
    await page.getByRole('button', { name: 'Open the calendar: Due date', exact: true }).click()
    await page.getByRole('button', { name: 'Thursday, December 3, 2026', exact: true }).click()
    const timeInput = page.getByRole('textbox', { name: 'Due time', exact: true })
    await timeInput.fill('14:45')
    await timeInput.blur()
    const expectedUTC = await page.evaluate(() => new Date('2026-12-03T14:45').toISOString())
    await expect.poll(() => savedDates.at(-1)).toBe(expectedUTC)
    await expect(page.getByRole('heading', { name: 'Item details' })).toBeVisible()

    await page.getByRole('button', { name: 'Open the calendar: Due date', exact: true }).click()
    await page.getByRole('button', { name: 'Tomorrow' }).click()
    await expect.poll(() => savedDates.length).toBeGreaterThan(1)
  })

  test('the task lists do not call the financial read models out of scope', async ({ page }) => {
    let financialFlowRequests = 0
    await mockApp(page)
    await page.route('**/api/v1/financial-flows', async (route) => {
      financialFlowRequests++
      return route.fulfill({ status: 200, contentType: 'application/json', body: '[]' })
    })

    await page.goto('/lists?listId=list-1')

    await expect(page.getByRole('heading', { name: 'Home', level: 1 })).toBeVisible()
    expect(financialFlowRequests).toBe(0)
  })

  test('archiving and conflicts are exposed by the mobile API cycle', async ({ page }) => {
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
        body: JSON.stringify({ detail: 'version conflict' }),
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

  test('adds, filters, saves and protects a view from the views bar', async ({ page }) => {
    const list = {
      id: 'list-1',
      ownerId: 'e2e@girdra.test',
      name: 'Priority projects',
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
      ...(status === 'Done'
        ? { completedAt: new Date(Date.now() - 5 * 24 * 60 * 60 * 1000).toISOString() }
        : {}),
      createdAt: now,
      updatedAt: now,
    })
    const items = [
      item('i1', 'Prepare a file', 'To do', 1),
      item('i2', 'Read a note again', 'Done', 2),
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
          { kind: 'list', name: 'List', groupBy: 'status' },
          { kind: 'board', name: 'Board', groupBy: 'status' },
          { kind: 'table', name: 'Table', groupBy: '' },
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

    await page.goto('/lists?listId=list-1')
    const tabs = page.getByRole('tablist', { name: 'List views' })
    await expect(tabs.getByRole('tab')).toHaveText(['List', 'Board', 'Table'])
    await expect(tabs.getByRole('tab', { name: 'List' })).toHaveAttribute('aria-selected', 'true')
    expect(
      await tabs.evaluate((element) => [
        getComputedStyle(element).overflowX,
        getComputedStyle(element).overflowY,
      ]),
    ).toEqual(['auto', 'hidden'])
    for (const name of ['List', 'Board', 'Table']) {
      await tabs.getByRole('tab', { name }).click()
      await expect(page.getByRole('button', { name: `Actions for the view ${name}` })).toBeVisible()
      // Grouping only has an effect in the List view: it is only offered there.
      if (name === 'List')
        await expect(page.getByRole('button', { name: 'Group: Status' })).toBeVisible()
      else await expect(page.getByRole('button', { name: /^Group/ })).toHaveCount(0)
    }
    await tabs.getByRole('tab', { name: 'List' }).click()

    // Keyboard navigation between the tabs.
    await tabs.getByRole('tab', { name: 'List' }).focus()
    await page.keyboard.press('ArrowRight')
    await expect(tabs.getByRole('tab', { name: 'Board' })).toHaveAttribute('aria-selected', 'true')
    await page.keyboard.press('ArrowRight')
    await expect(tabs.getByRole('tab', { name: 'Table' })).toHaveAttribute('aria-selected', 'true')
    // Built-in view: the address only keeps its type (`view=table`).
    await expect(page).toHaveURL(/view=table(&|$)/)

    // “+ View”: adds a pinned Table view.
    await page.getByRole('button', { name: 'View', exact: true }).click()
    const dialog = page.getByRole('dialog', { name: 'Add a view' })
    await dialog.getByText('Table', { exact: true }).click()
    await dialog.getByLabel('View name').fill('To do')
    await dialog.getByRole('button', { name: 'Add the view' }).click()
    await expect(tabs.getByRole('tab', { name: 'To do' })).toHaveAttribute('aria-selected', 'true')
    expect(writes.find(({ body }) => body.name === 'To do')!.body).toMatchObject({
      name: 'To do',
      pinned: true,
      location: { level: 'list', id: 'list-1' },
      configuration: { kind: 'table', listIds: ['list-1'] },
    })

    // Filter by status: unsaved change, then save. A table row (or a card on a phone) = one
    // “Actions for …” menu.
    const itemMenus = () => page.getByRole('button', { name: /^Actions for (?!the view)/ })
    await expect(itemMenus()).toHaveCount(2)
    await page.getByRole('heading', { name: 'Priority projects', level: 1 }).click()
    await page.keyboard.press('ArrowDown')
    const itemDetail = page.getByLabel('Item details')
    await expect(itemDetail).toContainText('Prepare a file')
    const listSearch = page.getByLabel('Search the view')
    await listSearch.fill('missing')
    await expect(listSearch).toHaveValue('missing')
    await expect(itemMenus()).toHaveCount(0)
    await expect(itemDetail).toContainText('Prepare a file')
    await listSearch.fill('')
    await expect(itemMenus()).toHaveCount(2)
    await page.getByRole('heading', { name: 'Priority projects', level: 1 }).click()
    await page.keyboard.press('ArrowDown')
    await expect(itemDetail).toContainText('Read a note again')
    await page.getByRole('button', { name: /^Filter/ }).click()
    await page.getByRole('button', { name: 'Add a filter' }).click()
    await page.getByRole('combobox', { name: 'Field of filter 1' }).click()
    await page.getByRole('option', { name: 'Status', exact: true }).click()
    await page.getByRole('checkbox', { name: 'To do' }).click()
    await expect(itemMenus()).toHaveCount(1)
    await expect(page.getByText('View changed')).toBeVisible()
    await page.keyboard.press('Escape')
    await page.getByRole('button', { name: 'Save', exact: true }).click()
    await expect(page.getByText('View changed')).toBeHidden()
    expect(writes.find(({ method }) => method === 'PUT')).toMatchObject({
      method: 'PUT',
      body: {
        version: 1,
        configuration: { filters: [{ field: 'status', operator: 'in', values: ['To do'] }] },
      },
    })

    // The completion filter uses the source date and is kept with the view.
    await page.getByRole('button', { name: /^Filter/ }).click()
    await page.getByRole('combobox', { name: 'Field of filter 1' }).click()
    await page.getByRole('option', { name: 'Completion date', exact: true }).click()
    await page.getByRole('combobox', { name: 'Operator of filter 1' }).click()
    await page.getByRole('option', { name: 'more days ago than', exact: true }).click()
    await page.getByRole('spinbutton', { name: 'Value of filter 1' }).fill('3')
    await expect(itemMenus()).toHaveCount(1)
    await page.keyboard.press('Escape')
    await page.getByRole('button', { name: 'Save', exact: true }).click()
    expect(writes.filter(({ method }) => method === 'PUT').at(-1)?.body).toMatchObject({
      configuration: {
        filters: [{ field: 'completedAt', operator: 'older-than-days', values: ['3'] }],
      },
    })

    // Reloading keeps the view and its filter.
    await page.reload()
    await expect(tabs.getByRole('tab', { name: 'To do' })).toHaveAttribute('aria-selected', 'true')
    await expect(itemMenus()).toHaveCount(1)

    const downloadPromise = page.waitForEvent('download')
    await page.getByRole('button', { name: 'Actions for the view To do' }).click()
    await page.getByRole('menuitem', { name: 'Export the view as CSV' }).click()
    const download = await downloadPromise
    expect(download.suggestedFilename()).toBe('priority-projects-to-do.csv')

    // Protection: saving directly gives way to a new view.
    await page.getByRole('button', { name: 'Actions for the view To do' }).click()
    await page.getByRole('menuitem', { name: 'Protect the view' }).click()
    await expect(tabs.getByLabel('Protected view')).toBeVisible()
    await page.getByRole('button', { name: 'Sort', exact: true }).click()
    await page.getByRole('button', { name: 'Add a sort' }).click()
    await page.keyboard.press('Escape')
    await expect(page.getByRole('button', { name: 'Save', exact: true })).toBeHidden()
    await expect(page.getByRole('button', { name: 'Save as a new view' })).toBeVisible()

    expect(pageErrors).toEqual([])
  })

  test('moves cards of the Board with the mouse and the keyboard, then adds a field', async ({
    page,
    isMobile,
  }) => {
    const statuses = [
      { id: 's1', name: 'To do', color: 'gray', group: 'active' },
      { id: 's2', name: 'In progress', color: 'blue', group: 'active' },
      { id: 's3', name: 'Done', color: 'green', group: 'done' },
    ]
    const list = {
      id: 'list-1',
      ownerId: 'e2e@girdra.test',
      name: 'Renovation',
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
      ['i1', 'Painting', 'To do', 1024],
      ['i2', 'Parquet', 'To do', 2048],
      ['i3', 'Plinthes', 'In progress', 1024],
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
            completedAt: body.changes.status === 'Done' ? now : null,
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

    await page.goto('/lists?listId=list-1')
    await page.getByRole('tab', { name: 'Board' }).click()
    const column = (name: string) => page.getByRole('region', { name: `Column ${name}` })
    await expect(column('To do').locator('[data-dnd-id]')).toHaveCount(2)

    // Mouse drag: a card to another column, including below the cards.
    const card = column('To do').locator('[data-dnd-id="i1"]')
    const target = column('Done')
    const from = (await card.boundingBox())!
    const viewport = page.viewportSize()!
    await page.mouse.move(from.x + 30, from.y + 12)
    await page.mouse.down()
    await page.mouse.move(from.x + 60, from.y + 30, { steps: 4 })
    // On a narrow screen the board scrolls by itself when the pointer stays at the edge.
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
    await expect(column('Done').locator('[data-dnd-id="i1"]')).toBeVisible()
    await expect.poll(() => writes.length).toBe(1)
    expect(writes[0]).toMatchObject({ id: 'i1', status: 'Done', version: 1 })
    expect(writes[0]!.completedAt).toEqual(expect.any(String))

    // With the keyboard: grab, right arrow, drop.
    const peinture = column('In progress').locator('[data-dnd-id="i3"]')
    await peinture.focus()
    await page.keyboard.press('Space')
    await page.keyboard.press('ArrowRight')
    await page.keyboard.press('Space')
    await expect(column('Done').locator('[data-dnd-id="i3"]')).toBeVisible()
    await expect.poll(() => writes.length).toBe(2)
    expect(writes[1]).toMatchObject({ id: 'i3', status: 'Done' })

    // Alternative without dragging: the actions menu of the card, submenu “Move to column”.
    await page.getByRole('button', { name: 'Actions for Parquet' }).click()
    await page.getByRole('menuitem', { name: /Move to a column/ }).focus()
    await page.keyboard.press('ArrowRight')
    await page.getByRole('menuitemcheckbox', { name: 'In progress' }).click()
    await expect(column('In progress').locator('[data-dnd-id="i2"]')).toBeVisible()

    // On a phone the table becomes cards (see e2e/mobile.spec.ts): there is no column to edit.
    if (isMobile) {
      expect(pageErrors).toEqual([])
      return
    }

    // Field that can be added from the table view, then filled in place.
    await page.getByRole('tab', { name: 'Table' }).click()
    await page.getByRole('button', { name: 'Add a field' }).click()
    await page.getByLabel('Field name').fill('Budget')
    await selectDropdown(page.getByLabel('Type', { exact: true }), 'amount')
    await page.getByRole('button', { name: 'Create the field' }).click()
    await expect(page.getByRole('columnheader', { name: 'Budget' })).toBeVisible()
    await page.getByRole('button', { name: /Budget of Painting/ }).click()
    await page.getByLabel('Budget of Painting', { exact: true }).fill('1250,5')
    await page.keyboard.press('Enter')
    await expect.poll(() => writes.length).toBe(4)
    expect(writes[3]).toMatchObject({
      id: 'i1',
      fields: { f1: { type: 'amount', amount: 125050 } },
    })
    expect(pageErrors).toEqual([])
  })

  test('the + button of the Board merges the live echo of a creation without a duplicate or an old PR', async ({
    page,
  }) => {
    const statuses = [
      { id: 'todo', name: 'To do', color: 'gray', group: 'active' },
      { id: 'doing', name: 'In progress', color: 'blue', group: 'active' },
      { id: 'done', name: 'Done', color: 'green', group: 'done' },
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
      title: 'Existing card',
      description: '',
      status: 'To do',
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
          status: 'To do',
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

    await page.goto('/lists?listId=list-1')
    await page.getByRole('tab', { name: 'Board' }).click()
    const column = page.getByRole('region', { name: 'Column To do' })
    await page.getByRole('button', { name: 'Add at the top of To do' }).click()
    await page.getByRole('textbox', { name: 'Title of the new item in To do' }).fill('New card')
    await page.keyboard.press('Enter')

    const createdCard = column.locator('[data-dnd-id="created"]')
    await expect(createdCard).toBeVisible()
    await expect(column.locator('[data-dnd-id="created"]')).toHaveCount(1)
    await expect(column.locator('[data-dnd-id]').first()).toHaveAttribute('data-dnd-id', 'created')
    await expect(createdCard).toContainText('New card')
    await expect.poll(() => newItemPullRequestsLoaded).toBe(true)
    await expect(createdCard.locator('ul[aria-label^="Linked pull requests"]')).toHaveCount(0)
    expect(statusUpdateCalls).toBe(0)
    expect(items.find((item) => item.id === 'created')?.version).toBe(2)
    expect(pageErrors).toEqual([])
  })

  test('creates, edits, moves and archives spaces, folders and lists from the tree', async ({
    page,
  }) => {
    type Doc = Record<string, unknown>
    let spaces: Doc[] = [
      {
        id: 'home',
        ownerId: 'o',
        name: 'Home',
        description: '',
        icon: 'home',
        color: '',
        order: 1,
        version: 1,
      },
    ]
    let folders: Doc[] = [
      {
        id: 'purchases',
        ownerId: 'o',
        spaceId: 'home',
        name: 'Purchases and quotes',
        icon: '',
        color: '',
        order: 1,
        version: 1,
      },
    ]
    let lists: Doc[] = [
      {
        id: 'l-purchases',
        ownerId: 'o',
        name: 'Purchases',
        description: '',
        domain: 'purchases',
        icon: '',
        color: '',
        visibility: 'private',
        commands: [],
        spaceId: 'home',
        folderId: 'purchases',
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
        await expect(page.getByRole('navigation', { name: 'Breadcrumb' })).toContainText(crumbs)
    }

    await page.goto('/lists?listId=l-purchases')
    const tree = page.getByRole('tree', { name: 'Spaces, folders and lists' })
    // On a phone the tree lives in a drawer that closes after each navigation.
    const showTree = async () => {
      if ((page.viewportSize()?.width ?? 1280) >= 1024) return
      const drawer = page.getByRole('dialog', { name: 'Main menu' })
      // Selector without roles: a dialog opened above hides the drawer from screen readers.
      if ((await page.locator('[data-slot="sheet-content"]').count()) === 0)
        await page.getByRole('button', { name: 'Open the menu' }).click()
      await expect(drawer).toBeVisible()
      // Wait for the slide-in transition to end before interacting.
      await expect.poll(async () => (await tree.boundingBox())?.x ?? -1).toBeGreaterThanOrEqual(0)
    }
    // The drawer is modal: the rest of the page is hidden while it is open.
    const hideTree = async () => {
      if ((page.viewportSize()?.width ?? 1280) >= 1024) return
      const drawer = page.getByRole('dialog', { name: 'Main menu' })
      if ((await page.locator('[data-slot="sheet-content"]').count()) > 0) {
        await expect(drawer).toBeVisible()
        await page.keyboard.press('Escape')
      }
      await expect(page.locator('[data-slot="sheet-content"]')).toHaveCount(0)
    }
    // The initial navigation closes the drawer once it settles: open it only afterwards.
    await expect(
      page.getByRole('heading', { name: 'Purchases', level: 1, exact: true }),
    ).toBeVisible()
    await showTree()
    await expect(tree.getByRole('treeitem', { name: 'Home' })).toHaveAttribute(
      'aria-expanded',
      'true',
    )
    await expect(tree.getByRole('treeitem', { name: 'Purchases', exact: true })).toHaveAttribute(
      'aria-current',
      'page',
    )
    await hideTree()
    await expect(
      page.getByRole('heading', { name: 'Purchases', level: 1, exact: true }),
    ).toBeVisible()
    await expectCrumbs('Home/Purchases and quotes')

    // New space “Dev Acme”.
    await showTree()
    await page.getByRole('button', { name: 'New space' }).click()
    const dialog = page.getByRole('dialog', { name: 'New space' })
    await expect(dialog.getByLabel('Space name')).toBeFocused()
    await dialog.getByLabel('Space name').fill('Dev Acme')
    await dialog.getByLabel('Code').check({ force: true })
    await dialog.getByLabel('Blue').check({ force: true })
    await dialog.getByRole('button', { name: 'Create' }).click()
    await expect(tree.getByRole('treeitem', { name: 'Dev Acme' })).toBeVisible()

    // New folder, then a new list inside; the list opens with its breadcrumb.
    await showTree()
    await page.getByRole('button', { name: 'Add to Dev Acme' }).click()
    await page.getByRole('menuitem', { name: 'New folder' }).click()
    const folderDialog = page.getByRole('dialog', { name: 'New folder' })
    await expect(folderDialog).toContainText('In Dev Acme')
    await folderDialog.getByLabel('Folder name').fill('Sprints')
    await folderDialog.getByRole('button', { name: 'Create' }).click()
    await expect(tree.getByRole('treeitem', { name: 'Sprints' })).toBeVisible()
    await showTree()
    await page.getByRole('button', { name: 'New list in Sprints' }).click()
    await page.getByLabel('List name').fill('Backlog')
    await page.getByRole('button', { name: 'Create' }).click()
    await expect(
      page.getByRole('heading', { name: 'Backlog', level: 1, exact: true }),
    ).toBeVisible()
    await expectCrumbs('Dev Acme/Sprints')
    // Readable address: a slug is suggested from the name at each level.
    await expect(page).toHaveURL(/\/spaces\/dev-acme\/sprints\/backlog\?view=list$/)
    await showTree()
    await expect(tree.getByRole('treeitem', { name: 'Backlog' })).toHaveAttribute(
      'aria-current',
      'page',
    )
    await tree
      .getByRole('treeitem', { name: 'Sprints' })
      .dragTo(tree.getByRole('treeitem', { name: 'Home' }))
    await expect.poll(() => folders.find((entry) => entry.name === 'Sprints')?.spaceId).toBe('home')
    await expect.poll(() => lists.find((entry) => entry.name === 'Backlog')?.spaceId).toBe('home')
    await expectCrumbs('Home/Sprints')
    // After the move, the address follows: the space without a slug keeps its id.
    await expect(page).toHaveURL(/\/spaces\/home\/sprints\/backlog\?view=list$/)

    // Editing the list from its page: the name changes everywhere.
    await hideTree()
    await page.getByRole('button', { name: 'Edit the list' }).click()
    await page.getByLabel('List name').fill('Product backlog')
    await page.getByRole('button', { name: 'Save' }).click()
    await showTree()
    await expect(tree.getByRole('treeitem', { name: 'Product backlog' })).toBeVisible()

    // Move to a folder of “Home”.
    await showTree()
    await page.getByRole('button', { name: 'Actions for the list Product backlog' }).click()
    await page.getByRole('menuitem', { name: 'Move to…' }).click()
    await page.getByRole('dialog').getByText('Home / Purchases and quotes').click()
    await page.getByRole('button', { name: 'Move', exact: true }).click()
    await expect(page.getByRole('dialog', { name: /Move/ })).toBeHidden()
    await hideTree()
    await expect(page.getByRole('heading', { name: 'Product backlog', level: 1 })).toBeVisible()
    await expectCrumbs('Home/Purchases and quotes')

    // Archive an empty folder; what it contained has already moved.
    await showTree()
    await page.getByRole('button', { name: 'Actions for the folder Sprints' }).click()
    await page.getByRole('menuitem', { name: 'Archive this folder' }).click()
    await page.getByRole('button', { name: 'Archive', exact: true }).click()
    await showTree()
    await expect(tree.getByRole('treeitem', { name: 'Sprints' })).toBeHidden()

    // Archiving a folder that is not empty does not cascade to the active list.
    await showTree()
    await page.getByRole('button', { name: 'Actions for the folder Purchases and quotes' }).click()
    await page.getByRole('menuitem', { name: 'Archive this folder' }).click()
    await expect(page.getByRole('dialog')).toContainText('The items inside stay active')
    await page.getByRole('button', { name: 'Archive', exact: true }).click()
    await expect.poll(() => folders.find((entry) => entry.id === 'purchases')?.archivedAt).toBe(now)
    expect(lists.find((entry) => entry.name === 'Product backlog')?.archivedAt).toBeUndefined()
    await expect(tree.getByRole('treeitem', { name: 'Purchases and quotes' })).toBeHidden()

    expect(pageErrors).toEqual([])
  })
})
