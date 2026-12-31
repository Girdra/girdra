import { expect, test } from '@playwright/test'

test('rejoue les invalidations dans l’ordre et relit les éléments concernés', async ({ page }) => {
  await page.goto('/')

  const result = await page.evaluate(async () => {
    const modulePath = '/src/lib/sync/engine.ts'
    const { SyncEngine } = await import(/* @vite-ignore */ modulePath)
    const fetches: string[] = []
    const engine = new SyncEngine({
      workspaceId: 'workspace-1',
      transport: {
        readEvents: async () => ({ events: [], headSeq: 0 }),
        fetchItem: async (id: string) => {
          fetches.push(id)
          return {
            id,
            listId: 'list-1',
            type: 'task',
            title: `Nouvelle version ${id}`,
            description: '',
            status: 'En cours',
            order: 1,
            version: fetches.length,
          }
        },
      },
    })
    engine.replaceSnapshot([], 0)
    const event = (seq: number, entityId: string) => ({
      id: `event-${seq}`,
      workspaceId: 'workspace-1',
      seq,
      entity: 'item',
      entityId,
      version: seq,
      op: 'updated',
      occurredAt: '2026-01-01T00:00:00Z',
    })

    await engine.applyEvents([event(1, 'item-a'), event(2, 'item-b')])
    return {
      fetches,
      cursor: engine.cursor,
      itemA: engine.getItem('item-a')?.title,
      itemB: engine.getItem('item-b')?.title,
    }
  })

  expect(result).toEqual({
    fetches: ['item-a', 'item-b'],
    cursor: 2,
    itemA: 'Nouvelle version item-a',
    itemB: 'Nouvelle version item-b',
  })
})
