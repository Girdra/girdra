import { afterEach, describe, expect, it, vi } from 'vitest'
import { api, type TaskType } from '@/lib/api'
import { resetWorkspaceScopeForTests, setActiveWorkspace } from '@/lib/workspaceScope'

afterEach(() => {
  vi.unstubAllGlobals()
  resetWorkspaceScopeForTests()
})

const stub = () => {
  const fetchMock = vi.fn(
    async () =>
      new Response('{}', { status: 200, headers: { 'Content-Type': 'application/json' } }),
  )
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}
const lastCall = (fetchMock: ReturnType<typeof stub>) => {
  const [url, init] = fetchMock.mock.calls.at(-1)! as unknown as [string, RequestInit]
  return { url, body: init.body ? JSON.parse(String(init.body)) : undefined }
}

describe('active space of the types, templates and recurrences', () => {
  it('reads and writes the types in the space of the open list', async () => {
    const fetchMock = stub()
    setActiveWorkspace('space-7')
    await api.listTaskTypes()
    expect(lastCall(fetchMock).url).toContain('workspaceId=space-7')
    await api.createTaskType({ name: 'Bug' })
    expect(lastCall(fetchMock).body).toMatchObject({
      workspaceId: 'space-7',
      name: 'Bug',
      active: true,
    })
    await api.retireTaskType({ id: 'type-1', version: 7 } as TaskType, 'type-2')
    expect(lastCall(fetchMock)).toEqual({
      url: '/api/v1/task-types/type-1/replace-and-archive',
      body: { version: 7, targetTypeId: 'type-2' },
    })
    await api.replaceBaseTaskType({ id: 'type-2', workspaceId: 'space-7', version: 8 } as TaskType)
    expect(lastCall(fetchMock)).toEqual({
      url: '/api/v1/task-types/base-task/replace',
      body: { workspaceId: 'space-7', targetTypeId: 'type-2', version: 8 },
    })
  })

  it('stores the templates in the same space, with light fields', async () => {
    const fetchMock = stub()
    setActiveWorkspace('space-7')
    await api.listItemTemplates(false, 'space-maintenance')
    expect(lastCall(fetchMock).url).toContain('workspaceId=space-maintenance')
    await api.createItemTemplate({
      name: 'Visite',
      itemType: 'task',
      fields: [{ name: 'Priority', type: 'select', order: 0, options: ['High'] }],
    })
    expect(lastCall(fetchMock).body).toMatchObject({
      workspaceId: 'space-7',
      fields: [{ name: 'Priority', type: 'select', order: 0, options: ['High'] }],
    })
  })

  it('fills the recurrence rule with the item, its space and an explicit time zone', async () => {
    const fetchMock = stub()
    setActiveWorkspace('space-7')
    const target = { id: 'i1', listId: 'l1', title: 'Read' }
    const input = {
      frequency: 'weekly' as const,
      interval: 1,
      weekdays: [1 as const],
      startAt: '2026-03-02T00:00:00Z',
      strategy: 'reuse_task' as const,
    }
    await api.saveRecurrenceRule(target, input)
    expect(lastCall(fetchMock).body).toMatchObject({
      workspaceId: 'space-7',
      target: 'task',
      targetId: 'i1',
      itemId: 'i1',
      listId: 'l1',
      title: 'Read',
      timezone: 'UTC',
      strategy: 'reuse_task',
    })
    await api.saveRecurrenceRule(target, { ...input, strategy: 'new_task' })
    expect(lastCall(fetchMock).body).not.toHaveProperty('itemId')
    await api.saveRecurrenceRule({ ...target, workspaceId: 'space-maintenance' }, input)
    expect(lastCall(fetchMock).body).toMatchObject({ workspaceId: 'space-maintenance' })
    await api.previewRecurrence(target, input, '2026-03-01T00:00:00Z', 5)
    expect(lastCall(fetchMock).body).toMatchObject({
      count: 5,
      from: '2026-03-01T00:00:00Z',
      rule: { targetId: 'i1', strategy: 'reuse_task' },
    })
  })
})

describe('configuration of push notifications', () => {
  it('only reads the dedicated public configuration', async () => {
    const fetchMock = stub()
    await api.webPushConfiguration()
    expect(lastCall(fetchMock).url).toBe('/api/v1/notification-subscriptions/config')
  })
})
