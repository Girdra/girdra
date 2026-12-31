import { describe, expect, it, vi } from 'vitest'
import { SyncEngine, type JournalEvent, type SyncTransport } from './engine'
import type { OrganizationItem } from '@/lib/api'

const item = (id: string, title: string): OrganizationItem => ({
  id,
  listId: 'list-1',
  type: 'task',
  title,
  description: '',
  status: 'À faire',
  order: 1,
  version: 1,
})

const event = (seq: number, id = 'item-1'): JournalEvent => ({
  id: `event-${seq}`,
  workspaceId: 'workspace-1',
  seq,
  entity: 'item',
  entityId: id,
  version: seq,
  op: 'updated',
  occurredAt: '2026-01-01T00:00:00Z',
})

const transport = (fetchItem: SyncTransport['fetchItem']): SyncTransport => ({
  readEvents: vi.fn(async () => ({ events: [], headSeq: 0 })),
  fetchItem,
})

describe('SyncEngine', () => {
  it('normalizes items, re-fetches invalidations, and ignores duplicates and old events', async () => {
    const refetch = vi.fn(async () => item('item-1', 'Valeur fraîche'))
    const engine = new SyncEngine({ workspaceId: 'workspace-1', transport: transport(refetch) })
    engine.replaceSnapshot([item('item-1', 'Ancienne valeur')], 0)

    await engine.applyEvents([event(1), event(1), event(2)])

    expect(refetch).toHaveBeenCalledTimes(2)
    expect(engine.getItem('item-1')?.title).toBe('Valeur fraîche')
    expect(engine.cursor).toBe(2)
  })

  it('stops at a sequence gap without advancing over missing events', async () => {
    const refetch = vi.fn(async () => item('item-1', 'Rafraîchi'))
    const engine = new SyncEngine({ workspaceId: 'workspace-1', transport: transport(refetch) })

    expect(await engine.applyEvents([event(1), event(3), event(4)])).toBe(false)
    expect(engine.cursor).toBe(1)
    expect(refetch).toHaveBeenCalledTimes(1)
    expect(engine.state).toBe('catching-up')
  })

  it('re-fetches archived items and removes only the missing item', async () => {
    const fetchItem = vi.fn(async () => null)
    const engine = new SyncEngine({
      workspaceId: 'workspace-1',
      transport: transport(fetchItem),
    })
    engine.replaceSnapshot([item('item-1', 'Archivé')], 0)

    await engine.applyEvents([{ ...event(1), op: 'archived' }])

    expect(fetchItem).toHaveBeenCalledWith('item-1')
    expect(engine.getItem('item-1')).toBeUndefined()
  })

  it('keeps richer same-version items and never regresses a snapshot version', () => {
    const engine = new SyncEngine({
      workspaceId: 'workspace-1',
      transport: transport(async () => null),
    })
    const rich = { ...item('item-1', 'Valeur locale'), version: 3, description: 'Description REST' }
    engine.replaceSnapshot([rich], 4)
    const current = engine.getItem('item-1')

    engine.replaceSnapshot([{ ...rich, version: 2, description: '' }], 2)

    expect(engine.getItem('item-1')).toBe(current)
    expect(engine.getItem('item-1')?.description).toBe('Description REST')
  })

  it('marks snapshot items partial until a journal fetch provides their description', async () => {
    const engine = new SyncEngine({
      workspaceId: 'workspace-1',
      transport: transport(async () => ({
        ...item('item-1', 'Titre canonique'),
        description: 'Description complète',
      })),
    })
    engine.replaceSnapshot([{ ...item('item-1', 'Valeur snapshot'), syncSnapshotPartial: true }], 0)
    expect(engine.getItem('item-1')?.syncSnapshotPartial).toBe(true)

    await engine.applyEvents([event(1)])

    expect(engine.getItem('item-1')?.description).toBe('Description complète')
    expect(engine.getItem('item-1')?.syncSnapshotPartial).toBeUndefined()
  })

  it('revokes only the item that left this workspace scope', async () => {
    const fetchItem = vi.fn(async () => null)
    const engine = new SyncEngine({
      workspaceId: 'workspace-1',
      transport: transport(fetchItem),
    })
    engine.replaceSnapshot([item('item-1', 'Moved'), item('item-2', 'Still here')], 0)

    await engine.applyEvents([{ ...event(1), op: 'scope_revoked' }])

    expect(fetchItem).not.toHaveBeenCalled()
    expect(engine.getItem('item-1')).toBeUndefined()
    expect(engine.getItem('item-2')?.title).toBe('Still here')
    expect(engine.cursor).toBe(1)
  })

  it('does not persist with an adapter but no in-memory key', async () => {
    const save = vi.fn(async () => {})
    const engine = new SyncEngine({
      workspaceId: 'workspace-1',
      persistence: { load: vi.fn(async () => ({ items: [], cursor: 0 })), save },
    })
    engine.replaceSnapshot([item('item-1', 'Valeur')], 0)
    await engine.persistCache()
    expect(save).not.toHaveBeenCalled()
  })

  it('does not persist with a key but no encrypted adapter', async () => {
    const key = await crypto.subtle.generateKey({ name: 'AES-GCM', length: 256 }, false, [
      'encrypt',
    ])
    const engine = new SyncEngine({ workspaceId: 'workspace-1', storageKey: key })
    engine.replaceSnapshot([item('item-1', 'Donnée sensible')], 0)

    await engine.persistCache()

    expect(engine.getItem('item-1')?.title).toBe('Donnée sensible')
  })

  it('restores and persists the durable cursor with encrypted items', async () => {
    const key = await crypto.subtle.generateKey({ name: 'AES-GCM', length: 256 }, false, [
      'encrypt',
    ])
    const cachedItems = [item('item-1', 'Cache local')]
    const save = vi.fn(async () => {})
    const persistence = {
      load: vi.fn(async () => ({ items: cachedItems, cursor: 41 })),
      save,
    }
    const engine = new SyncEngine({
      workspaceId: 'workspace-1',
      persistence,
      storageKey: key,
      transport: transport(async () => item('item-1', 'À jour')),
    })

    await engine.loadCache()
    await engine.applyEvents([event(42)])
    await engine.persistCache()

    expect(engine.cursor).toBe(42)
    expect(save).toHaveBeenCalledWith([item('item-1', 'À jour')], key, 42)
  })

  it('persists sensitive data through the encrypted adapter with its in-memory key', async () => {
    const key = await crypto.subtle.generateKey({ name: 'AES-GCM', length: 256 }, false, [
      'encrypt',
    ])
    const persisted: Uint8Array[] = []
    const save = vi.fn(async (items: OrganizationItem[], storageKey: CryptoKey) => {
      const iv = crypto.getRandomValues(new Uint8Array(12))
      const encrypted = await crypto.subtle.encrypt(
        { name: 'AES-GCM', iv },
        storageKey,
        new TextEncoder().encode(JSON.stringify(items)),
      )
      persisted.push(new Uint8Array(encrypted))
    })
    const engine = new SyncEngine({
      workspaceId: 'workspace-1',
      persistence: { load: vi.fn(async () => ({ items: [], cursor: 0 })), save },
      storageKey: key,
    })
    engine.replaceSnapshot([item('item-1', 'Donnée sensible')], 0)

    await engine.persistCache()

    expect(save).toHaveBeenCalledWith(
      [{ ...item('item-1', 'Donnée sensible'), syncSnapshotPartial: true }],
      key,
      0,
    )
    expect(persisted).toHaveLength(1)
    expect(new TextDecoder().decode(persisted[0])).not.toContain('Donnée sensible')
  })

  it('excludes attachment properties from the in-memory item cache', async () => {
    const engine = new SyncEngine({
      workspaceId: 'workspace-1',
      transport: transport(async () => ({
        ...item('item-1', 'Avec pièce jointe'),
        attachments: ['file'],
      })),
    })
    await engine.applyEvents([event(1)])

    expect(engine.getItem('item-1')).not.toHaveProperty('attachments')
  })
})
