import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { ApiError, api, type OrganizationItem } from '@/lib/api'
import { getAccessToken, refreshAccessToken, request } from '@/lib/api/client'
import { LIVE_UPDATE, type LiveResource } from '@/composables/useLiveUpdates'
import { SyncEngine, type JournalEvent, type JournalPage, type SyncState } from '@/lib/sync/engine'
import { IndexedDbItemStorage } from '@/lib/sync/indexed-db-storage'
import { isSyncReplicaEnabled } from '@/lib/sync/feature'

type SyncSnapshot = {
  workspaceId: string
  cursor: number
  items: OrganizationItem[]
}

type ReplicaView = {
  state: SyncState
  itemsByList: Record<string, OrganizationItem[]>
  cursor: number
  hydrated: boolean
  snapshotReady: boolean
  error: string
}

type ReplicaViewListener = (view: ReplicaView) => void

const CATCH_UP_INTERVAL_MS = 10_000
const SNAPSHOT_INTERVAL_MS = 120_000
const MAX_RECONNECT_DELAY_MS = 15_000

async function decodeRootKey(value: string): Promise<CryptoKey> {
  const base64 = value.replace(/-/g, '+').replace(/_/g, '/')
  const decoded = atob(base64.padEnd(Math.ceil(base64.length / 4) * 4, '='))
  const bytes = Uint8Array.from(decoded, (character) => character.charCodeAt(0))
  const key = await crypto.subtle.importKey('raw', bytes, 'HKDF', false, ['deriveKey'])
  bytes.fill(0)

  return key
}

function delay(milliseconds: number, signal: AbortSignal): Promise<void> {
  return new Promise((resolve) => {
    if (signal.aborted) {
      resolve()
      return
    }

    const finish = () => {
      clearTimeout(timer)
      signal.removeEventListener('abort', finish)
      resolve()
    }
    const timer = setTimeout(finish, milliseconds)
    signal.addEventListener('abort', finish, { once: true })
  })
}

function itemsByList(items: Iterable<OrganizationItem>): Record<string, OrganizationItem[]> {
  const grouped: Record<string, OrganizationItem[]> = {}
  for (const item of items) (grouped[item.listId] ??= []).push(item)
  for (const values of Object.values(grouped)) {
    values.sort((left, right) => left.order - right.order || left.id.localeCompare(right.id))
  }
  return grouped
}

function resourceFor(event: JournalEvent): LiveResource {
  if (event.entity === 'item' || event.entity.startsWith('item_')) return 'item'
  if (event.entity === 'list' || event.entity === 'field') return 'list'
  return 'workspace'
}

class WorkspaceReplica {
  readonly state = ref<SyncState>('offline')
  readonly items = shallowRef<Record<string, OrganizationItem[]>>({})
  readonly cursor = ref(0)
  readonly hydrated = ref(false)
  readonly snapshotReady = ref(false)
  readonly error = ref('')

  private readonly abort = new AbortController()
  private readonly channel: BroadcastChannel | null
  private readonly lockName: string
  private readonly persistence: IndexedDbItemStorage
  private engine: SyncEngine | null = null
  private etag = ''
  private snapshotRequest: Promise<void> | null = null
  private catchUpRequest: Promise<void> | null = null
  private stateQueue: Promise<void> = Promise.resolve()
  private readonly pendingInvalidations: JournalEvent[] = []
  private persistTimer: ReturnType<typeof setTimeout> | undefined

  constructor(
    readonly ownerId: string,
    readonly workspaceId: string,
    private readonly onChange: ReplicaViewListener,
  ) {
    this.lockName = 'girdra-sync-leader'
    this.persistence = new IndexedDbItemStorage({ ownerId, workspaceId })
    this.channel =
      typeof BroadcastChannel === 'undefined'
        ? null
        : new BroadcastChannel(
            `girdra-sync:${encodeURIComponent(ownerId)}:${encodeURIComponent(workspaceId)}:updates`,
          )
    this.channel?.addEventListener('message', this.onBroadcast)
    if (typeof window !== 'undefined') {
      window.addEventListener('online', this.onOnline)
      window.addEventListener('offline', this.onOffline)
    }
  }

  async start(): Promise<void> {
    if (!isSyncReplicaEnabled()) return
    try {
      const keyResponse = await api.getSyncCacheKey()
      if (this.abort.signal.aborted) return
      const key = await decodeRootKey(keyResponse.key)
      this.engine = new SyncEngine({
        workspaceId: this.workspaceId,
        persistence: this.persistence,
        storageKey: key,
        onEvent: (event) => this.pendingInvalidations.push(event),
        transport: {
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
        },
      })

      try {
        await this.engine.loadCache()
        this.hydrated.value = true
        this.state.value = this.engine.state
      } catch {
        // The adapter clears an unreadable cache (for example after key rotation).
        this.engine.items.clear()
        this.engine.cursor = 0
        this.engine.state = 'snapshot'
        this.state.value = this.engine.state
        this.hydrated.value = true
      }
      this.publish()
      if (this.abort.signal.aborted) return

      void this.runSnapshotLoop()
      void this.runCatchUpLoop()
      void this.runLeadershipLoop()
    } catch {
      this.error.value = 'La réplique locale est temporairement indisponible.'
      this.state.value = navigator.onLine ? 'degraded' : 'offline'
      this.publish()
    }
  }

  stop(): void {
    this.abort.abort()
    if (this.persistTimer) {
      clearTimeout(this.persistTimer)
      void this.engine?.persistCache().catch(() => undefined)
    }
    this.channel?.removeEventListener('message', this.onBroadcast)
    this.channel?.close()
    if (typeof window !== 'undefined') {
      window.removeEventListener('online', this.onOnline)
      window.removeEventListener('offline', this.onOffline)
    }
    this.engine = null
  }

  private readonly onBroadcast = (message: MessageEvent<unknown>) => {
    const value = message.data as { type?: unknown; cursor?: unknown } | null
    if (value?.type === 'advanced' && Number.isSafeInteger(value.cursor)) {
      void this.catchUp()
    }
  }

  private readonly onOnline = () => {
    if (!this.engine) return
    this.state.value = 'catching-up'
    void this.catchUp()
    this.publish()
  }

  private readonly onOffline = () => {
    if (!this.engine) return
    this.state.value = 'offline'
    this.publish()
  }

  private publish(): void {
    const engine = this.engine
    if (engine) {
      this.cursor.value = engine.cursor
      this.items.value = itemsByList(engine.items.values())
    }
    this.onChange({
      state: this.state.value,
      itemsByList: this.items.value,
      cursor: this.cursor.value,
      hydrated: this.hydrated.value,
      snapshotReady: this.snapshotReady.value,
      error: this.error.value,
    })
    for (const event of this.pendingInvalidations.splice(0)) this.announceInvalidation(event)
  }

  private async exclusive<T>(work: () => Promise<T>): Promise<T> {
    const next = this.stateQueue.then(work, work)
    this.stateQueue = next.then(
      () => undefined,
      () => undefined,
    )
    return next
  }

  private announceInvalidation(event: JournalEvent): void {
    const itemId = event.entity === 'item' ? event.entityId : undefined
    const item = itemId ? this.engine?.getItem(itemId) : undefined
    window.dispatchEvent(
      new CustomEvent(LIVE_UPDATE, {
        detail: {
          workspaceId: this.workspaceId,
          ...(itemId ? { itemId } : {}),
          ...(item ? { listId: item.listId } : {}),
          version: event.version,
          resource: resourceFor(event),
          stateApplied: true,
        },
      }),
    )
  }

  private async runSnapshotLoop(): Promise<void> {
    while (!this.abort.signal.aborted) {
      try {
        await this.refreshSnapshot(!this.etag)
        await this.catchUp()
        await delay(SNAPSHOT_INTERVAL_MS, this.abort.signal)
      } catch {
        if (this.abort.signal.aborted) return
        this.error.value = 'Le snapshot de synchronisation n’a pas pu être rechargé.'
        this.state.value = navigator.onLine ? 'degraded' : 'offline'
        this.publish()
        await delay(5_000, this.abort.signal)
      }
    }
  }

  private async refreshSnapshot(force: boolean): Promise<void> {
    if (this.snapshotRequest) {
      await this.snapshotRequest
      if (force && !this.abort.signal.aborted) return this.refreshSnapshot(true)
      return
    }
    this.snapshotRequest = this.fetchSnapshot(force).finally(() => {
      this.snapshotRequest = null
    })
    return this.snapshotRequest
  }

  private async fetchSnapshot(force: boolean): Promise<void> {
    const engine = this.engine
    if (!engine) return

    while (!this.abort.signal.aborted) {
      const headers = new Headers({ Accept: 'application/json' })
      if (!force && this.etag) headers.set('If-None-Match', this.etag)
      const response = await this.authenticatedFetch(
        `/v1/sync/snapshot?workspaceId=${encodeURIComponent(this.workspaceId)}`,
        { headers },
      )
      if (response.status === 304) {
        this.snapshotReady.value = true
        return
      }
      if (response.status === 503) {
        const retryAfter = Number(response.headers.get('Retry-After') ?? '1')
        await delay(Math.max(1, retryAfter) * 1000, this.abort.signal)
        force = true
        continue
      }
      if (!response.ok) throw new ApiError('Le snapshot est indisponible.', response.status)

      const snapshot = (await response.json()) as SyncSnapshot
      if (
        snapshot.workspaceId !== this.workspaceId ||
        !Number.isSafeInteger(snapshot.cursor) ||
        snapshot.cursor < 0 ||
        !Array.isArray(snapshot.items)
      ) {
        throw new Error('Réponse de snapshot invalide.')
      }

      await this.exclusive(async () => {
        engine.replaceSnapshot(snapshot.items, snapshot.cursor)
        this.state.value = engine.state
        this.etag = response.headers.get('ETag') ?? ''
        this.snapshotReady.value = true
        await engine.persistCache()
        this.publish()
      })
      return
    }
  }

  private async runCatchUpLoop(): Promise<void> {
    while (!this.abort.signal.aborted) {
      await this.catchUp()
      await delay(CATCH_UP_INTERVAL_MS, this.abort.signal)
    }
  }

  private async catchUp(): Promise<void> {
    if (this.catchUpRequest) return this.catchUpRequest
    this.catchUpRequest = this.catchUpFromJournal().finally(() => {
      this.catchUpRequest = null
    })
    return this.catchUpRequest
  }

  private async catchUpFromJournal(): Promise<void> {
    const engine = this.engine
    if (!engine || this.abort.signal.aborted) return
    try {
      const contiguous = await this.exclusive(async () => {
        const reachedHead = await engine.synchronize()
        if (reachedHead) {
          await engine.persistCache()
          this.state.value = engine.state
          this.error.value = ''
          this.publish()
        }
        return reachedHead
      })
      if (!contiguous && !this.abort.signal.aborted) {
        await this.refreshSnapshot(true)
        await this.catchUpFromSnapshot()
      }
    } catch (error) {
      if (this.abort.signal.aborted) return
      if (error instanceof ApiError && error.status === 410) {
        try {
          await this.refreshSnapshot(true)
          await this.catchUpFromSnapshot()
        } catch {
          this.error.value = 'Le rechargement du snapshot après expiration a échoué.'
          this.state.value = navigator.onLine ? 'degraded' : 'offline'
          this.publish()
        }
        return
      }
      this.error.value = 'Le rattrapage de synchronisation a échoué.'
      this.state.value = navigator.onLine ? 'degraded' : 'offline'
      this.publish()
    }
  }

  private async catchUpFromSnapshot(): Promise<void> {
    const engine = this.engine
    if (!engine) return
    const reachedHead = await this.exclusive(async () => {
      const synchronized = await engine.synchronize()
      if (synchronized) {
        await engine.persistCache()
        this.state.value = engine.state
        this.error.value = ''
        this.publish()
      }
      return synchronized
    })
    if (!reachedHead) throw new Error('Journal discontinuity after snapshot reload.')
  }

  private async runLeadershipLoop(): Promise<void> {
    if (typeof navigator === 'undefined' || !navigator.locks) return

    while (!this.abort.signal.aborted) {
      let acquired = false
      try {
        await navigator.locks.request(
          this.lockName,
          { mode: 'exclusive', ifAvailable: true },
          async (lock) => {
            if (!lock) return
            acquired = true
            await this.runEventStream()
          },
        )
      } catch (error) {
        // `ifAvailable` returns no lock when another tab owns the stream.
        if (this.abort.signal.aborted) return
      }
      if (!this.abort.signal.aborted && !acquired) await delay(1_000, this.abort.signal)
    }
  }

  private async runEventStream(): Promise<void> {
    let retries = 0
    while (!this.abort.signal.aborted) {
      try {
        await this.catchUp()
        const engine = this.engine
        if (!engine) return
        const headers = new Headers({
          Accept: 'text/event-stream',
          'Last-Event-ID': String(engine.cursor),
        })
        const response = await this.authenticatedFetch(
          `/v1/sync/events/stream?workspaceId=${encodeURIComponent(this.workspaceId)}&after=${engine.cursor}`,
          { headers },
        )
        if (!response.ok)
          throw new ApiError('Le flux de synchronisation est indisponible.', response.status)
        this.state.value = 'online'
        if (this.engine) this.engine.state = 'online'
        this.publish()
        await this.consumeEventStream(response)
        retries = 0
        await delay(250, this.abort.signal)
      } catch {
        if (this.abort.signal.aborted) return
        retries += 1
        this.state.value = navigator.onLine ? 'degraded' : 'offline'
        this.publish()
        const backoff = Math.min(1_000 * 2 ** Math.min(retries, 4), MAX_RECONNECT_DELAY_MS)
        await delay(backoff * (0.8 + Math.random() * 0.4), this.abort.signal)
      }
    }
  }

  private async consumeEventStream(response: Response): Promise<void> {
    if (!response.body) throw new Error('Le flux SSE n’a pas de corps.')
    const reader = response.body.getReader()
    const decoder = new TextDecoder()
    let buffer = ''
    let eventName = ''
    let data: string[] = []

    const dispatch = async () => {
      const name = eventName
      const payload = data.join('\n')
      eventName = ''
      data = []
      if (name === 'resync') {
        await this.refreshSnapshot(true)
        await this.catchUp()
        this.channel?.postMessage({ type: 'advanced', cursor: this.engine?.cursor ?? 0 })
        return
      }
      if (name !== 'journal' || !payload) return

      const event = JSON.parse(payload) as JournalEvent
      if (event.workspaceId !== this.workspaceId || !Number.isSafeInteger(event.seq)) return
      const engine = this.engine
      if (!engine) return
      const contiguous = await this.exclusive(async () => {
        const result = await engine.applyEvents([event])
        if (result) {
          this.queuePersist()
          this.publish()
        }
        return result
      })
      if (!contiguous) await this.catchUpFromJournal()
      this.channel?.postMessage({ type: 'advanced', cursor: this.engine?.cursor ?? 0 })
    }

    const consumeLine = async (line: string) => {
      if (!line) {
        await dispatch()
        return
      }
      if (line.startsWith(':')) return
      const separator = line.indexOf(':')
      const field = separator < 0 ? line : line.slice(0, separator)
      const value = separator < 0 ? '' : line.slice(separator + 1).replace(/^ /, '')
      if (field === 'event') eventName = value
      else if (field === 'data') data.push(value)
    }

    while (!this.abort.signal.aborted) {
      const result = await reader.read()
      if (result.done) {
        buffer += decoder.decode()
        if (buffer) await consumeLine(buffer)
        return
      }
      buffer += decoder.decode(result.value, { stream: true })
      const lines = buffer.split(/\r?\n/)
      buffer = lines.pop() ?? ''
      for (const line of lines) await consumeLine(line)
    }
  }

  private async authenticatedFetch(path: string, init: RequestInit): Promise<Response> {
    const send = async (retried = false): Promise<Response> => {
      let token = getAccessToken()
      if (!token && !(await refreshAccessToken()))
        throw new ApiError('Votre session a expiré.', 401)
      token = getAccessToken()
      const headers = new Headers(init.headers)
      if (token) headers.set('Authorization', `Bearer ${token}`)
      const response = await fetch(`/api${path}`, {
        ...init,
        credentials: 'include',
        cache: 'no-store',
        headers,
        signal: this.abort.signal,
      })
      if (response.status === 401 && !retried && (await refreshAccessToken())) return send(true)
      if (response.status === 401) window.dispatchEvent(new Event('girdra-auth-required'))
      return response
    }
    return send()
  }

  private queuePersist(): void {
    if (this.persistTimer) return
    this.persistTimer = setTimeout(() => {
      this.persistTimer = undefined
      void this.engine?.persistCache().catch(() => {
        this.error.value = 'Le cache local chiffré n’a pas pu être enregistré.'
        this.publish()
      })
    }, 250)
  }
}

/**
 * Keeps one encrypted workspace replica per active list. A Web Lock owns the
 * SSE connection; other tabs catch up from the durable journal every 10 seconds.
 */
export function useSyncReplica(ownerId: () => string, workspaceId: () => string) {
  const state = ref<SyncState>('offline')
  const items = shallowRef<Record<string, OrganizationItem[]>>({})
  const cursor = ref(0)
  const hydrated = ref(false)
  const snapshotReady = ref(false)
  const error = ref('')
  let current: WorkspaceReplica | null = null

  const stopWatch = watch(
    () => [ownerId(), workspaceId()] as const,
    ([owner, workspace]) => {
      current?.stop()
      current = null
      items.value = {}
      cursor.value = 0
      hydrated.value = false
      snapshotReady.value = false
      error.value = ''
      if (!isSyncReplicaEnabled() || !owner || !workspace) {
        state.value = 'offline'
        return
      }

      const replica = new WorkspaceReplica(owner, workspace, (view) => {
        state.value = view.state
        items.value = view.itemsByList
        cursor.value = view.cursor
        hydrated.value = view.hydrated
        snapshotReady.value = view.snapshotReady
        error.value = view.error
      })
      current = replica
      void replica.start()
    },
    { immediate: true },
  )

  onBeforeUnmount(() => {
    stopWatch()
    current?.stop()
    current = null
  })

  return {
    state: computed(() => state.value),
    itemsByList: computed(() => items.value),
    cursor: computed(() => cursor.value),
    hydrated: computed(() => hydrated.value),
    snapshotReady: computed(() => snapshotReady.value),
    error: computed(() => error.value),
  }
}
