import { beforeEach, describe, expect, it, vi } from 'vitest'
import { api, STALE_MESSAGE } from './api'

function response(body: unknown = {}) {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { 'Content-Type': 'application/json' },
  })
}
function requestBody(call = 0) {
  return JSON.parse(String(vi.mocked(fetch).mock.calls[call]?.[1]?.body)) as Record<string, unknown>
}

describe('hardened API client', () => {
  beforeEach(() =>
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation(() => Promise.resolve(response())),
    ),
  )

  it('exposes the search and the versioned life cycle of item comments', async () => {
    const comment = {
      id: 'comment-1',
      itemId: 'item-1',
      body: '**Markdown**',
      author: 'owner@example.test',
      version: 3,
      createdAt: '2026-11-21T12:00:00Z',
      updatedAt: '2026-11-21T12:00:00Z',
    }
    vi.mocked(fetch).mockImplementation(async () => response(comment))

    await api.listItemComments('item-1', 'keyword')
    await api.createItemComment('item-1', '**Markdown**')
    await api.updateItemComment(comment, 'Updated')
    await api.archiveItemComment(comment)
    await api.listItemComments('item-1', '', false, 'next-page', 10)

    expect(fetch).toHaveBeenNthCalledWith(
      1,
      '/api/v1/items/item-1/comments?q=keyword&archived=false&limit=50',
      expect.anything(),
    )
    expect(requestBody(1)).toEqual({ body: '**Markdown**', visibility: 'internal' })
    expect(fetch).toHaveBeenNthCalledWith(
      3,
      '/api/v1/items/item-1/comments/comment-1',
      expect.objectContaining({ method: 'PUT' }),
    )
    expect(requestBody(2)).toEqual({ body: 'Updated', version: 3 })
    expect(fetch).toHaveBeenNthCalledWith(
      4,
      '/api/v1/items/item-1/comments/comment-1/archive',
      expect.objectContaining({ method: 'POST' }),
    )
    expect(requestBody(3)).toEqual({ version: 3 })
    expect(fetch).toHaveBeenNthCalledWith(
      5,
      '/api/v1/items/item-1/comments?archived=false&cursor=next-page&limit=10',
      expect.anything(),
    )
  })

  it('exposes the typed links, their history and their versioned mutations', async () => {
    const link = {
      id: 'link-1',
      ownerId: 'owner-1',
      itemId: 'item-1',
      kind: 'web' as const,
      url: 'https://example.test/page',
      title: 'Documentation',
      version: 3,
      createdAt: '2026-11-21T12:00:00Z',
      updatedAt: '2026-11-21T12:00:00Z',
    }
    vi.mocked(fetch).mockImplementation(async () => response(link))

    await api.listItemLinks('item 1')
    await api.listItemLinkHistory('item-1')
    await api.createItemLink('item-1', { kind: 'web', url: link.url, title: link.title })
    await api.updateItemLink('item-1', link)
    await api.archiveItemLink('item-1', link)

    expect(fetch).toHaveBeenNthCalledWith(1, '/api/v1/items/item%201/links', expect.anything())
    expect(fetch).toHaveBeenNthCalledWith(
      2,
      '/api/v1/items/item-1/links/history',
      expect.anything(),
    )
    expect(requestBody(2)).toEqual({ kind: 'web', url: link.url, title: link.title })
    expect(fetch).toHaveBeenNthCalledWith(
      4,
      '/api/v1/items/item-1/links/link-1',
      expect.objectContaining({ method: 'PUT' }),
    )
    expect(requestBody(3)).toMatchObject({ version: 3, kind: 'web' })
    expect(requestBody(4)).toEqual({ version: 3 })
  })

  it('lists the synchronized GitHub issues of a space without starting a synchronization', async () => {
    await api.listGitHubIssueLinks('space-1')
    expect(fetch).toHaveBeenCalledWith(
      '/api/v1/github/issue-links?workspaceId=space-1',
      expect.anything(),
    )
  })

  it('uses the server resources of the views and follow-up lists', async () => {
    await api.listSavedViews('purchases')
    await api.createSavedView({
      name: 'Purchases',
      domain: 'purchases',
      filters: {},
      sort: 'name',
      groupBy: '',
      density: 'compact',
    })
    await api.archiveSavedView('view-1', 2)
    await api.listFollowUpLists()

    expect(fetch).toHaveBeenNthCalledWith(
      1,
      '/api/v1/saved-views?domain=purchases',
      expect.anything(),
    )
    expect(requestBody(1)).toMatchObject({ name: 'Purchases', domain: 'purchases' })
    expect(requestBody(2)).toEqual({ version: 2 })
    expect(fetch).toHaveBeenNthCalledWith(4, '/api/v1/follow-up-lists', expect.anything())
  })

  it('merges the concurrent initializations of the standard views of a list', async () => {
    const [first, concurrent] = await Promise.all([
      api.ensureStandardViews('list-atomic'),
      api.ensureStandardViews('list-atomic'),
    ])

    expect(first).toEqual(concurrent)
    expect(fetch).toHaveBeenCalledTimes(1)
    expect(fetch).toHaveBeenCalledWith(
      '/api/v1/saved-views/ensure-standard',
      expect.objectContaining({ method: 'POST' }),
    )
    expect(requestBody()).toEqual({ listId: 'list-atomic' })
  })

  it('uses the server read model for the configurable dashboards', async () => {
    await api.listProductivityDashboards()
    await api.createProductivityDashboard({
      name: 'Purchase follow-up',
      listIds: ['list-1'],
      widgets: [{ id: 'count', title: 'Items', kind: 'count' }],
    })
    await api.getProductivityDashboard('dashboard-1')

    expect(fetch).toHaveBeenNthCalledWith(1, '/api/v1/dashboards', expect.anything())
    expect(requestBody(1)).toMatchObject({
      listIds: ['list-1'],
      widgets: [expect.objectContaining({ kind: 'count' })],
    })
    expect(fetch).toHaveBeenNthCalledWith(
      3,
      '/api/v1/dashboards/dashboard-1/read-model',
      expect.anything(),
    )
  })

  it('loads the field definitions of a list to set up its widgets', async () => {
    await api.listOrganizationFields('list-1')
    expect(fetch).toHaveBeenCalledWith('/api/v1/fields?listId=list-1', expect.anything())
  })

  it('reorders a location with a single versioned command', async () => {
    await api.reorderOrganizationHierarchy('list', [
      { id: 'list-b', version: 3, order: 1 },
      { id: 'list-a', version: 4, order: 2 },
    ])

    expect(fetch).toHaveBeenCalledTimes(1)
    expect(fetch).toHaveBeenCalledWith(
      '/api/v1/hierarchy/reorder',
      expect.objectContaining({ method: 'POST' }),
    )
    expect(requestBody()).toEqual({
      kind: 'list',
      targets: [
        { id: 'list-b', version: 3, order: 1 },
        { id: 'list-a', version: 4, order: 2 },
      ],
    })
  })

  it('only asks for the active items by default', async () => {
    await api.listOrganizationItems('list-1')
    await api.listOrganizationItems('list-1', true)

    expect(fetch).toHaveBeenNthCalledWith(
      1,
      '/api/v1/items?listId=list-1&archived=false',
      expect.anything(),
    )
    expect(fetch).toHaveBeenNthCalledWith(
      2,
      '/api/v1/items?listId=list-1&archived=true',
      expect.anything(),
    )
  })

  it('asks for the light list without descriptions and marks its items as partial', async () => {
    vi.mocked(fetch).mockImplementation(async () =>
      response([{ id: 'a', listId: 'list-1', title: 'A', description: '', version: 1 }]),
    )

    const items = await api.listOrganizationItems('list-1', false, { summary: true })

    expect(fetch).toHaveBeenCalledWith(
      '/api/v1/items?listId=list-1&archived=false&summary=true',
      expect.anything(),
    )
    expect(items[0]?.syncSnapshotPartial).toBe(true)
  })

  it('does not send the description of a partial item so that it is never erased', async () => {
    const partial = {
      id: 'a',
      listId: 'list-1',
      type: 'task',
      title: 'A',
      description: '',
      status: 'Not started',
      order: 1,
      version: 2,
      syncSnapshotPartial: true,
    }
    await api.saveOrganizationItem(partial, { title: 'Renamed' })
    await api.saveOrganizationItem({ ...partial, syncSnapshotPartial: false }, { title: 'B' })

    expect(requestBody(0)).not.toHaveProperty('description')
    expect(requestBody(1)).toHaveProperty('description', '')
  })

  it('sends the version with an update and an archive', async () => {
    await api.updateOption('option-1', { type: 'room', label: 'Cuisine', order: 1, version: 4 })
    await api.archiveOption('option-1', 5)
    expect(requestBody(0)).toMatchObject({ version: 4 })
    expect(requestBody(1)).toEqual({ version: 5 })
  })

  it('sends the explicit modes that keep the runtime secrets', async () => {
    await api.updateRuntimeSettings({
      googleClientId: 'client',
      googleClientSecret: { mode: 'keep' },
      googleRedirectUrl: 'https://girdra.test/api/auth/callback',
      allowedGoogleEmail: 'owner@girdra.test',
      sessionSecret: { mode: 'replace', value: 'new-secret' },
      appDomain: 'girdra.test',
      authDisabled: false,
      mcpEnabled: true,
      mcpPublicBaseUrl: 'https://girdra.test',
      mcpAllowedOrigins: ['https://claude.example'],
      mcpAccessTokenTtlSeconds: 900,
      mcpCodeTtlSeconds: 300,
      mcpRefreshTokenTtlSeconds: 2592000,
      mcpSessionTimeoutSeconds: 1800,
      objectStorageEnabled: true,
      objectStorageEndpoint: 'https://s3.example.test',
      objectStorageRegion: 'fr-par',
      objectStorageBucket: 'documents',
      objectStoragePrefix: 'girdra',
      objectStorageAccessKeyId: 'access',
      objectStorageSecretKey: { mode: 'keep' },
      objectStorageUsePathStyle: true,
      version: 3,
    })
    expect(fetch).toHaveBeenCalledWith(
      '/api/v1/settings/runtime',
      expect.objectContaining({ method: 'PUT' }),
    )
    expect(requestBody()).toMatchObject({
      googleClientSecret: { mode: 'keep' },
      sessionSecret: { mode: 'replace', value: 'new-secret' },
      mcpEnabled: true,
      mcpAllowedOrigins: ['https://claude.example'],
      mcpSessionTimeoutSeconds: 1800,
      objectStorageEnabled: true,
      objectStorageSecretKey: { mode: 'keep' },
      version: 3,
    })
  })

  it('calls the notification and Web Push subscription routes', async () => {
    await api.notifications()
    await api.inboxNotifications('later')
    await api.createNotificationSubscription({
      channel: 'web_push',
      endpoint: 'https://push.example/subscription',
      expirationTime: null,
      keys: { p256dh: 'public-key', auth: 'auth-key' },
    })
    await api.markNotificationRead('notification-1')
    await api.markNotificationUnread('notification-1')
    await api.snoozeNotification('notification-1', '2026-08-21T09:00:00.000Z')
    await api.restoreNotification('notification-1')
    await api.markAllNotificationsRead()
    await api.archiveNotification('notification-1')
    await api.revokeNotificationSubscription('subscription-1')

    expect(fetch).toHaveBeenNthCalledWith(
      1,
      '/api/v1/notifications',
      expect.objectContaining({ cache: 'no-store' }),
    )
    expect(fetch).toHaveBeenNthCalledWith(
      2,
      '/api/v1/notifications?tab=later',
      expect.objectContaining({ cache: 'no-store' }),
    )
    expect(fetch).toHaveBeenNthCalledWith(
      3,
      '/api/v1/notification-subscriptions',
      expect.objectContaining({ method: 'POST' }),
    )
    expect(requestBody(2)).toMatchObject({
      channel: 'web_push',
      endpoint: 'https://push.example/subscription',
    })
    expect(fetch).toHaveBeenNthCalledWith(
      10,
      '/api/v1/notification-subscriptions/subscription-1/revoke',
      expect.objectContaining({ method: 'POST' }),
    )
  })

  it('refreshes the token then sends the upload again', async () => {
    vi.mocked(fetch)
      .mockResolvedValueOnce(new Response('{}', { status: 401 }))
      .mockResolvedValueOnce(response({ accessToken: 'renewed-token' }))
      .mockResolvedValueOnce(response({ id: 'attachment-1' }))

    await expect(
      api.uploadAttachment({ ownerType: 'item', itemId: 'item-1' }, 3, new File(['x'], 'x.txt')),
    ).resolves.toMatchObject({ id: 'attachment-1' })

    expect(fetch).toHaveBeenNthCalledWith(
      2,
      '/api/auth/refresh',
      expect.objectContaining({ method: 'POST' }),
    )
    expect(fetch).toHaveBeenNthCalledWith(
      3,
      '/api/v1/attachments',
      expect.objectContaining({ method: 'POST' }),
    )
    const replayHeaders = vi.mocked(fetch).mock.calls[2]?.[1]?.headers as Headers
    expect(replayHeaders.get('Authorization')).toBe('Bearer renewed-token')
    expect(replayHeaders.has('Content-Type')).toBe(false)
  })

  it('serializes the attachments', async () => {
    vi.mocked(fetch)
      .mockResolvedValueOnce(response({ id: 'attachment-1' }))
      .mockResolvedValueOnce(response({ 'item-1': 2, 'item-2': 0 }))
      .mockResolvedValueOnce(response({ id: 'attachment-1', originalFilename: 'new.pdf' }))

    await api.uploadAttachment(
      { ownerType: 'item', itemId: 'item-1' },
      4,
      new File(['x'], 'ancien.pdf'),
    )
    await expect(api.attachmentCounts('list-1', ['item-1', 'item-2'])).resolves.toEqual({
      'item-1': 2,
      'item-2': 0,
    })
    await expect(api.renameAttachment('attachment-1', 'new.pdf', 2)).resolves.toMatchObject({
      originalFilename: 'new.pdf',
    })

    const uploadBody = vi.mocked(fetch).mock.calls[0]?.[1]?.body as FormData
    expect(uploadBody.get('ownerType')).toBe('item')
    expect(uploadBody.get('itemId')).toBe('item-1')
    expect(fetch).toHaveBeenNthCalledWith(
      2,
      '/api/v1/attachments/counts?listId=list-1&itemIds=item-1%2Citem-2',
      expect.anything(),
    )
    expect(fetch).toHaveBeenNthCalledWith(
      3,
      '/api/v1/attachments/attachment-1/rename',
      expect.objectContaining({ method: 'POST' }),
    )
    expect(requestBody(2)).toEqual({ filename: 'new.pdf', version: 2 })
  })

  it('serializes the renewals between tabs with the lock of the browser', async () => {
    const request = vi.fn(async (_name: string, callback: () => Promise<boolean>) => callback())
    vi.stubGlobal('navigator', { locks: { request } })
    vi.mocked(fetch).mockResolvedValue(response({ accessToken: 'shared-token' }))

    await expect(api.refresh()).resolves.toBe(true)

    expect(request).toHaveBeenCalledWith('girdra-auth-refresh', expect.any(Function))
    expect(fetch).toHaveBeenCalledWith(
      '/api/auth/refresh',
      expect.objectContaining({ method: 'POST', credentials: 'include' }),
    )
    vi.unstubAllGlobals()
  })

  it('keeps the simple renewal when the browser has no locks', async () => {
    vi.stubGlobal('navigator', {})
    vi.mocked(fetch).mockResolvedValue(response({ accessToken: 'token-without-lock' }))

    await expect(api.refresh()).resolves.toBe(true)

    expect(fetch).toHaveBeenCalledTimes(1)
    expect(fetch).toHaveBeenCalledWith(
      '/api/auth/refresh',
      expect.objectContaining({ method: 'POST', credentials: 'include' }),
    )
    vi.unstubAllGlobals()
  })

  it('translates the version conflicts', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('{}', { status: 409 })))
    await expect(api.dashboard()).rejects.toMatchObject({ message: STALE_MESSAGE, status: 409 })
  })
})
