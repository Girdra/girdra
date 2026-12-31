import { ApiError, request } from '@/lib/api/client'
import type { OrganizationItem } from '@/lib/api'

export type SyncState =
  'offline' | 'loading-cache' | 'snapshot' | 'online' | 'catching-up' | 'degraded'

export type JournalEvent = {
  id?: string
  workspaceId: string
  seq: number
  entity: string
  entityId: string
  version: number
  op: string
  occurredAt: string
}

export type JournalPage = { events: JournalEvent[]; headSeq: number }
export type EncryptedItemSnapshot = { items: OrganizationItem[]; cursor: number }

export type SyncTransport = {
  readEvents(workspaceId: string, after: number, limit: number): Promise<JournalPage>
  fetchItem(itemId: string): Promise<OrganizationItem | null>
}

/**
 * Implementations must encrypt item data with the supplied in-memory key before
 * writing it. The engine never manufactures, fetches, or persists that key.
 * Attachments are deliberately not part of this item cache contract.
 */
export type EncryptedItemStorage = {
  load(key: CryptoKey): Promise<EncryptedItemSnapshot>
  save(items: OrganizationItem[], key: CryptoKey, cursor: number): Promise<void>
}

export type SyncEngineOptions = {
  workspaceId: string
  transport?: SyncTransport
  persistence?: EncryptedItemStorage
  storageKey?: CryptoKey
  pageSize?: number
  onEvent?: (event: JournalEvent) => void
}

const defaultTransport: SyncTransport = {
  // Expected API contract: GET /api/v1/sync/events?workspaceId=...&after=...&limit=...
  // Cursor expiry/snapshot recovery is not wired here yet; callers can request a snapshot.
  readEvents: (workspaceId, after, limit) =>
    request<JournalPage>(
      `/v1/sync/events?${new URLSearchParams({
        workspaceId,
        after: String(after),
        limit: String(limit),
      })}`,
    ),
  fetchItem: async (itemId) => {
    try {
      return await request<OrganizationItem>(`/v1/items/${encodeURIComponent(itemId)}`)
    } catch (error) {
      if (error instanceof ApiError && error.status === 404) return null
      throw error
    }
  },
}

function omitAttachments(item: OrganizationItem): OrganizationItem {
  const { attachments: _attachments, ...cached } = item as OrganizationItem & {
    attachments?: unknown
  }
  return cached
}

export class SyncEngine {
  readonly items = new Map<string, OrganizationItem>()
  state: SyncState = 'offline'
  cursor = 0
  private readonly transport: SyncTransport
  private readonly pageSize: number

  constructor(private readonly options: SyncEngineOptions) {
    this.transport = options.transport ?? defaultTransport
    this.pageSize = options.pageSize ?? 100
  }

  getItem(id: string): OrganizationItem | undefined {
    return this.items.get(id)
  }

  /** Call with a server-provided key only after the real key contract is available. */
  async loadCache(): Promise<void> {
    if (!this.options.persistence || !this.options.storageKey) {
      this.state = 'snapshot'
      return
    }
    this.state = 'loading-cache'
    const cached = await this.options.persistence.load(this.options.storageKey)
    for (const item of cached.items) this.items.set(item.id, omitAttachments(item))
    this.cursor = cached.cursor
    this.state = 'snapshot'
  }

  replaceSnapshot(items: OrganizationItem[], sequence: number): void {
    if (!Number.isSafeInteger(sequence) || sequence < 0)
      throw new Error('The sync snapshot cursor must be a non-negative safe integer.')

    const next = new Map<string, OrganizationItem>()
    for (const item of items) {
      const current = this.items.get(item.id)
      next.set(
        item.id,
        current && current.version >= item.version
          ? current
          : { ...omitAttachments(item), syncSnapshotPartial: true },
      )
    }
    this.items.clear()
    for (const [id, item] of next) this.items.set(id, item)
    this.cursor = sequence
    this.state = 'snapshot'
  }

  async persistCache(): Promise<void> {
    const { persistence, storageKey } = this.options
    if (!persistence || !storageKey) return
    // Only the encrypted adapter accepts cache writes; without it or its
    // in-memory key, data stays in memory and is never handed to persistence.
    await persistence.save([...this.items.values()].map(omitAttachments), storageKey, this.cursor)
  }

  async synchronize(): Promise<boolean> {
    this.state = 'catching-up'
    try {
      while (true) {
        const page = await this.transport.readEvents(
          this.options.workspaceId,
          this.cursor,
          this.pageSize,
        )
        const reachedContiguousEnd = await this.applyEvents(page.events)
        if (!reachedContiguousEnd) return false
        if (this.cursor >= page.headSeq) break
        if (page.events.length === 0) {
          this.state = 'degraded'
          return false
        }
      }
      this.state = 'online'
      return true
    } catch (error: unknown) {
      this.state = 'degraded'
      throw error
    }
  }

  /**
   * Journal entries invalidate an item; their payload is never treated as a patch.
   * A gap leaves the cursor at the last contiguous event for a safe replay.
   */
  async applyEvents(events: JournalEvent[]): Promise<boolean> {
    const ordered = [...events].sort((left, right) => left.seq - right.seq)
    for (const event of ordered) {
      if (event.seq <= this.cursor) continue
      if (event.seq !== this.cursor + 1) {
        this.state = 'catching-up'
        return false
      }
      if (event.entity === 'scope' || event.op === 'revoked') {
        this.items.clear()
      } else if (event.entity === 'item' && event.op === 'scope_revoked') {
        this.items.delete(event.entityId)
      } else if (event.entity === 'item') {
        const item = await this.transport.fetchItem(event.entityId)
        const current = this.items.get(event.entityId)
        if (!item || item.archivedAt) {
          if (!current || event.version >= current.version) this.items.delete(event.entityId)
        } else if (!current || item.version >= current.version) {
          const canonical = omitAttachments(item)
          delete canonical.syncSnapshotPartial
          delete canonical.localWritePending
          this.items.set(item.id, canonical)
        }
      }
      this.cursor = event.seq
      this.options.onEvent?.(event)
    }
    return true
  }
}
