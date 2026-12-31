import type { OrganizationItem, OrganizationList, ItemChanges } from '@/lib/api'
import { request } from '@/lib/api/client'
import { createSerialExecutor } from '@/pwa/serialExecutor'

const DATABASE = 'girdra-offline-v1'
const STORE = 'vault'
const STATE_ID = 'state'

export type OfflineOperation =
  | {
      id: string
      kind: 'create'
      listId: string
      item: OrganizationItem
      status: 'pending' | 'conflict'
    }
  | {
      id: string
      kind: 'update'
      item: OrganizationItem
      changes: ItemChanges
      status: 'pending' | 'conflict'
      rebase?: boolean
      uncertain?: boolean
      serverId?: string
    }

export type OfflineState = {
  ownerId: string
  lists: OrganizationList[]
  items: Record<string, OrganizationItem[]>
  recentListIds: string[]
  operations: OfflineOperation[]
}

type VaultRecord = {
  id: string
  keyId: string
  iv?: ArrayBuffer
  ciphertext?: ArrayBuffer
}

export type EncryptedOfflinePayload = {
  key: CryptoKey
  iv: ArrayBuffer
  ciphertext: ArrayBuffer
}

const emptyState = (ownerId = ''): OfflineState => ({
  ownerId,
  lists: [],
  items: {},
  recentListIds: [],
  operations: [],
})

type VaultKey = { key: CryptoKey; keyId: string }

const VAULT_KEY_INFO = 'girdra.offline-vault.v1'
const VAULT_LOCK = 'girdra-offline-vault'

// La clé du coffre est redérivée à chaque chargement à partir de la clé racine
// fournie par le serveur pour le compte authentifié : elle survit donc à F5,
// n’est jamais écrite sur disque et n’est récupérable qu’avec une session.
let sessionKey: Promise<VaultKey> | undefined
let sessionKeyId: string | undefined
let activeOwner = ''
const serialize = createSerialExecutor()
const completedCreateItems = new Map<string, string>()

export class OfflineVaultLockedError extends Error {
  constructor(readonly keyId: string) {
    super('Le coffre hors ligne appartient à un autre compte ou à une ancienne clé.')
    this.name = 'OfflineVaultLockedError'
  }
}

/** La clé du coffre n’a pas pu être obtenue (hors ligne ou session absente). */
export class OfflineVaultKeyUnavailableError extends Error {
  constructor(readonly cause?: unknown) {
    super('La clé du coffre hors ligne est indisponible tant que la connexion n’est pas rétablie.')
    this.name = 'OfflineVaultKeyUnavailableError'
  }
}

function decodeBase64Url(value: string): Uint8Array<ArrayBuffer> {
  const base64 = value.replace(/-/g, '+').replace(/_/g, '/')
  const decoded = atob(base64.padEnd(Math.ceil(base64.length / 4) * 4, '='))
  return Uint8Array.from(decoded, (character) => character.charCodeAt(0))
}

async function fetchVaultKey(): Promise<VaultKey> {
  // Sans session liée au cache (un utilisateur invité, ou personne), la clé n'est pas demandée.
  if (!activeOwner) throw new OfflineVaultKeyUnavailableError()
  let response: { key: string; keyId: string }
  try {
    response = await request<{ key: string; keyId: string }>('/v1/sync/cache-key')
  } catch (cause) {
    throw new OfflineVaultKeyUnavailableError(cause)
  }
  const bytes = decodeBase64Url(response.key)
  try {
    const root = await crypto.subtle.importKey('raw', bytes, 'HKDF', false, ['deriveKey'])
    const key = await crypto.subtle.deriveKey(
      {
        name: 'HKDF',
        hash: 'SHA-256',
        salt: new Uint8Array(32),
        info: new TextEncoder().encode(VAULT_KEY_INFO),
      },
      root,
      { name: 'AES-GCM', length: 256 },
      false,
      ['encrypt', 'decrypt'],
    )
    return { key, keyId: `${response.keyId}:${VAULT_KEY_INFO}` }
  } finally {
    bytes.fill(0)
  }
}

function vaultKey(): Promise<VaultKey> {
  if (!sessionKey) {
    const owner = activeOwner
    const pending = fetchVaultKey()
    sessionKey = pending
    pending.then(
      (resolved) => {
        if (sessionKey === pending && activeOwner === owner) sessionKeyId = resolved.keyId
      },
      () => {
        // Une clé indisponible (hors ligne) sera redemandée à la prochaine lecture.
        if (sessionKey === pending) sessionKey = undefined
      },
    )
  }
  return sessionKey
}

function resetSessionKey() {
  sessionKey = undefined
  sessionKeyId = undefined
}

// Plusieurs onglets du même compte partagent désormais le coffre : chaque
// lecture-modification-écriture est sérialisée entre onglets.
function withVaultLock<T>(operation: () => Promise<T>): Promise<T> {
  if (typeof navigator !== 'undefined' && navigator.locks)
    return navigator.locks.request(VAULT_LOCK, operation)
  return operation()
}

function database(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    if (typeof indexedDB === 'undefined') {
      reject(new Error('Le stockage hors ligne est indisponible.'))
      return
    }
    const request = indexedDB.open(DATABASE, 1)
    request.onupgradeneeded = () => request.result.createObjectStore(STORE, { keyPath: 'id' })
    request.onsuccess = () => {
      request.result.onversionchange = () => request.result.close()
      resolve(request.result)
    }
    request.onerror = () => reject(request.error)
  })
}

async function claimOrReadVault(db: IDBDatabase, vault: VaultKey): Promise<VaultRecord> {
  const encryptedEmptyState = await encryptOfflinePayload(emptyState(activeOwner), vault.key)
  const candidateRecord: VaultRecord = {
    id: STATE_ID,
    keyId: vault.keyId,
    iv: encryptedEmptyState.iv,
    ciphertext: encryptedEmptyState.ciphertext,
  }

  return new Promise((resolve, reject) => {
    const transaction = db.transaction(STORE, 'readwrite')
    const store = transaction.objectStore(STORE)
    const request = store.get(STATE_ID)
    let record: VaultRecord | undefined
    let failure: DOMException | null = null
    request.onsuccess = () => {
      record = request.result as VaultRecord | undefined
      if (record) return
      const add = store.add(candidateRecord)
      add.onsuccess = () => {
        record = candidateRecord
      }
      add.onerror = () => {
        failure = add.error
        transaction.abort()
      }
    }
    request.onerror = () => {
      failure = request.error
      transaction.abort()
    }
    transaction.oncomplete = () => {
      if (!record || record.keyId !== vault.keyId) {
        reject(new OfflineVaultLockedError(record?.keyId ?? 'unclaimed'))
        return
      }
      resolve(record)
    }
    transaction.onabort = () => reject(failure ?? transaction.error)
    transaction.onerror = () => reject(failure ?? transaction.error)
  })
}

export async function encryptOfflinePayload(
  state: OfflineState,
  key?: CryptoKey,
): Promise<EncryptedOfflinePayload> {
  const encryptionKey =
    key ??
    (await crypto.subtle.generateKey({ name: 'AES-GCM', length: 256 }, false, [
      'encrypt',
      'decrypt',
    ]))
  const iv = crypto.getRandomValues(new Uint8Array(12))
  const ciphertext = await crypto.subtle.encrypt(
    { name: 'AES-GCM', iv },
    encryptionKey,
    new TextEncoder().encode(JSON.stringify(state)),
  )
  return { key: encryptionKey, iv: iv.buffer, ciphertext }
}

export async function decryptOfflinePayload(
  payload: EncryptedOfflinePayload,
): Promise<OfflineState> {
  const plaintext = await crypto.subtle.decrypt(
    { name: 'AES-GCM', iv: payload.iv },
    payload.key,
    payload.ciphertext,
  )
  return { ...emptyState(), ...(JSON.parse(new TextDecoder().decode(plaintext)) as OfflineState) }
}

async function readState(db: IDBDatabase, vault: VaultKey): Promise<OfflineState> {
  const record = await claimOrReadVault(db, vault)
  if (!record.iv || !record.ciphertext) throw new OfflineVaultLockedError(record.keyId)
  try {
    const state = await decryptOfflinePayload({
      key: vault.key,
      iv: record.iv,
      ciphertext: record.ciphertext,
    })
    if (state.ownerId !== activeOwner) throw new OfflineVaultLockedError(record.keyId)
    return state
  } catch {
    // Never erase ciphertext that may belong to another account or an older key.
    throw new OfflineVaultLockedError(record.keyId)
  }
}

async function writeState(db: IDBDatabase, vault: VaultKey, state: OfflineState): Promise<void> {
  const encrypted = await encryptOfflinePayload(state, vault.key)
  await new Promise<void>((resolve, reject) => {
    const transaction = db.transaction(STORE, 'readwrite')
    const store = transaction.objectStore(STORE)
    const request = store.get(STATE_ID)
    let failure: Error | null = null
    request.onsuccess = () => {
      const record = request.result as VaultRecord | undefined
      if (!record || record.keyId !== vault.keyId) {
        failure = new OfflineVaultLockedError(record?.keyId ?? 'unclaimed')
        transaction.abort()
        return
      }
      const update = store.put({
        id: STATE_ID,
        keyId: vault.keyId,
        iv: encrypted.iv,
        ciphertext: encrypted.ciphertext,
      })
      update.onerror = () => {
        failure = update.error
        transaction.abort()
      }
    }
    request.onerror = () => {
      failure = request.error
      transaction.abort()
    }
    transaction.oncomplete = () => resolve()
    transaction.onabort = () => reject(failure ?? transaction.error)
    transaction.onerror = () => reject(failure ?? transaction.error)
  })
}

async function updateState<T>(update: (state: OfflineState) => T | Promise<T>): Promise<T> {
  return serialize(async () => {
    if (!activeOwner) throw new Error('Une session Girdra est requise pour le stockage hors ligne.')
    const vault = await vaultKey()
    return withVaultLock(async () => {
      const db = await database()
      try {
        const state = await readState(db, vault)
        state.ownerId = activeOwner
        const result = await update(state)
        await writeState(db, vault, state)
        return result
      } finally {
        db.close()
      }
    })
  })
}

function touchRecent(state: OfflineState, listId: string) {
  state.recentListIds = [listId, ...state.recentListIds.filter((id) => id !== listId)].slice(0, 10)
  for (const cachedId of Object.keys(state.items)) {
    if (!state.recentListIds.includes(cachedId)) delete state.items[cachedId]
  }
}

function invalidateCachedListItems(state: OfflineState, listId: string) {
  delete state.items[listId]
  state.recentListIds = state.recentListIds.filter((id) => id !== listId)
}

export async function cacheLists(lists: OrganizationList[]) {
  await updateState((state) => {
    state.lists = lists.filter((list) => !list.archivedAt)
  })
}

export async function cachedLists(): Promise<OrganizationList[]> {
  return updateState((state) => state.lists)
}

export async function cacheListItems(
  listId: string,
  items: OrganizationItem[],
): Promise<OrganizationItem[]> {
  return updateState((state) => {
    touchRecent(state, listId)
    const projected = reprojectQueuedItems(listId, items, state.operations)
    state.items[listId] = projected
    return projected
  })
}

export async function replaceCachedItem(listId: string, oldId: string, item: OrganizationItem) {
  await updateState((state) => {
    state.items[listId] = (state.items[listId] ?? []).map((current) =>
      current.id === oldId ? item : current,
    )
  })
  dispatchOfflineChanged()
}

export async function upsertCachedItem(item: OrganizationItem) {
  await updateState((state) => {
    touchRecent(state, item.listId)
    const items = state.items[item.listId] ?? []
    const index = items.findIndex((current) => current.id === item.id)
    if (item.archivedAt) {
      state.items[item.listId] = items.filter((current) => current.id !== item.id)
    } else if (index < 0) {
      state.items[item.listId] = [...items, item]
    } else {
      state.items[item.listId] = items.map((current) => (current.id === item.id ? item : current))
    }
  })
}

export async function cachedListItems(listId: string): Promise<OrganizationItem[] | undefined> {
  return updateState((state) =>
    state.recentListIds.includes(listId) ? state.items[listId] : undefined,
  )
}

export async function enqueueCreate(item: OrganizationItem): Promise<OrganizationItem> {
  const optimistic = { ...item, version: 0, offlinePending: true }
  await updateState((state) => {
    touchRecent(state, item.listId)
    state.items[item.listId] = [...(state.items[item.listId] ?? []), optimistic]
    state.operations.push({
      id: item.id,
      kind: 'create',
      listId: item.listId,
      item: optimistic,
      status: 'pending',
    })
  })
  dispatchOfflineChanged()
  return optimistic
}

export async function enqueueUpdate(
  item: OrganizationItem,
  changes: ItemChanges,
  uncertain = false,
): Promise<OrganizationItem> {
  let queuedItem = item
  let optimistic = { ...applyOptimisticChanges(item, changes), offlinePending: true }
  let remapped = false

  await updateState((state) => {
    const completed = completedCreateItems.get(item.id)
    if (completed) {
      queuedItem = state.items[item.listId]?.find((current) => current.id === completed) ?? {
        ...item,
        id: completed,
      }
      remapped = true
      optimistic = { ...applyOptimisticChanges(queuedItem, changes), offlinePending: true }
    }

    state.operations.push({
      id: crypto.randomUUID(),
      kind: 'update',
      item: queuedItem,
      changes,
      status: 'pending',
      ...(remapped ? { rebase: true } : {}),
      ...(uncertain ? { uncertain: true } : {}),
    })
    state.items[item.listId] = (state.items[item.listId] ?? []).map((current) =>
      current.id === queuedItem.id ? optimistic : current,
    )
  })
  dispatchOfflineChanged()
  return optimistic
}

export async function queuedOperations(): Promise<OfflineOperation[]> {
  return updateState((state) => state.operations)
}

export async function hasPendingOrCompletedCreate(temporaryId: string): Promise<boolean> {
  const operations = await queuedOperations()
  return (
    completedCreateItems.has(temporaryId) ||
    operations.some(
      (operation) =>
        operation.kind === 'create' &&
        operation.id === temporaryId &&
        operation.status === 'pending',
    )
  )
}

export async function removeOperation(id: string) {
  await updateState((state) => {
    state.operations = state.operations.filter((operation) => operation.id !== id)
  })
  dispatchOfflineChanged()
}

function applyOptimisticChanges(item: OrganizationItem, changes: ItemChanges): OrganizationItem {
  const { dueAt, completedAt, ...rest } = changes
  const next: OrganizationItem = { ...item, ...rest, version: item.version + 1 }
  if (dueAt === null) delete next.dueAt
  else if (dueAt !== undefined) next.dueAt = dueAt
  if (completedAt === null) delete next.completedAt
  else if (completedAt !== undefined) next.completedAt = completedAt
  return next
}

function rebaseQueuedChanges(
  item: OrganizationItem,
  operation: Extract<OfflineOperation, { kind: 'update' }>,
): ItemChanges {
  if (!operation.changes.fields) return operation.changes
  const before = operation.item.fields ?? {}
  const requested = operation.changes.fields
  const merged = { ...(item.fields ?? {}) }
  for (const fieldId of new Set([...Object.keys(before), ...Object.keys(requested)])) {
    if (JSON.stringify(before[fieldId]) === JSON.stringify(requested[fieldId])) continue
    if (fieldId in requested) merged[fieldId] = requested[fieldId]!
    else delete merged[fieldId]
  }
  return { ...operation.changes, fields: merged }
}

export function completeQueuedCreateFromState(
  state: OfflineState,
  operationId: string,
  temporaryId: string,
  saved: OrganizationItem,
): OrganizationItem {
  state.operations = state.operations.filter((operation) => operation.id !== operationId)
  let visible = saved
  for (const operation of state.operations) {
    if (
      operation.kind !== 'update' ||
      operation.item.id !== temporaryId ||
      operation.status !== 'pending'
    )
      continue
    operation.serverId = saved.id
    operation.rebase = true
    visible = applyOptimisticChanges(visible, rebaseQueuedChanges(visible, operation))
  }
  if (
    state.operations.some(
      (operation) => operation.kind === 'update' && operation.item.id === temporaryId,
    )
  )
    visible.offlinePending = true
  const items = state.items[saved.listId] ?? []
  const mapped = items.map((item) => (item.id === temporaryId ? visible : item))
  state.items[saved.listId] = mapped.some((item) => item.id === saved.id)
    ? mapped
    : [...mapped, visible]
  return visible
}

export async function completeQueuedCreate(
  operationId: string,
  temporaryId: string,
  saved: OrganizationItem,
) {
  let visible = saved
  try {
    await updateState((state) => {
      visible = completeQueuedCreateFromState(state, operationId, temporaryId, saved)
      completedCreateItems.set(temporaryId, saved.id)
    })
  } catch (cause) {
    completedCreateItems.delete(temporaryId)
    throw cause
  }
  dispatchOfflineChanged()
  if (typeof window !== 'undefined')
    window.dispatchEvent(
      new CustomEvent('girdra-offline-item-remapped', {
        detail: { temporaryId, item: visible },
      }),
    )
}

export function reprojectQueuedItems(
  listId: string,
  serverItems: OrganizationItem[],
  operations: OfflineOperation[],
): OrganizationItem[] {
  const visible = new Map(
    serverItems.filter((item) => !item.archivedAt).map((item) => [item.id, item]),
  )
  for (const operation of operations) {
    if (operation.kind === 'create' && operation.listId === listId && !visible.has(operation.id))
      visible.set(operation.id, operation.item)
  }
  for (const operation of operations) {
    if (
      operation.kind !== 'update' ||
      operation.item.listId !== listId ||
      operation.item.archivedAt
    )
      continue
    const current = visible.get(operation.serverId ?? operation.item.id)
    if (!current) continue
    const projected = applyOptimisticChanges(current, rebaseQueuedChanges(current, operation))
    projected.offlinePending = true
    visible.set(projected.id, projected)
  }
  return [...visible.values()]
}

export function completeQueuedUpdateFromState(
  state: OfflineState,
  operationId: string,
  saved: OrganizationItem,
  queueItemId = saved.id,
) {
  state.operations = state.operations.filter((operation) => operation.id !== operationId)
  let visible = saved
  const belongsToSavedItem = (
    operation: OfflineOperation,
  ): operation is Extract<OfflineOperation, { kind: 'update' }> =>
    operation.kind === 'update' &&
    [operation.item.id, operation.serverId].some((id) => id === queueItemId || id === saved.id)

  for (const operation of state.operations) {
    if (!belongsToSavedItem(operation) || operation.status !== 'pending') continue
    operation.rebase = true
    visible = applyOptimisticChanges(visible, rebaseQueuedChanges(visible, operation))
  }
  if (state.operations.some(belongsToSavedItem)) visible.offlinePending = true
  state.items[saved.listId] = (state.items[saved.listId] ?? []).map((item) =>
    item.id === saved.id ? visible : item,
  )
}

export async function completeQueuedUpdate(
  operationId: string,
  saved: OrganizationItem,
  queueItemId = saved.id,
) {
  await updateState((state) =>
    completeQueuedUpdateFromState(state, operationId, saved, queueItemId),
  )
  dispatchOfflineChanged()
}

export async function markOperationConflict(id: string) {
  await updateState((state) => {
    const operation = state.operations.find((entry) => entry.id === id)
    if (operation) operation.status = 'conflict'
  })
  dispatchOfflineChanged()
}

export async function markOperationUncertain(id: string) {
  await updateState((state) => {
    const operation = state.operations.find((entry) => entry.id === id && entry.kind === 'update')
    if (operation?.kind === 'update') operation.uncertain = true
  })
  dispatchOfflineChanged()
}

export async function pendingOperationCount(): Promise<number> {
  return updateState((state) => state.operations.length)
}

export async function offlineQueueSummary() {
  return updateState((state) => ({
    pending: state.operations.filter((operation) => operation.status === 'pending').length,
    conflicts: state.operations.filter((operation) => operation.status === 'conflict').length,
    conflictIds: state.operations
      .filter((operation) => operation.status === 'conflict')
      .map((operation) => operation.id),
  }))
}

export async function offlineItemSyncStatus(
  itemId: string,
): Promise<OfflineOperation['status'] | null> {
  return updateState((state) => {
    const operation = state.operations.find((entry) =>
      entry.kind === 'create'
        ? entry.id === itemId
        : entry.item.id === itemId || entry.serverId === itemId,
    )
    return operation?.status ?? null
  })
}

export function discardConflictFromState(state: OfflineState, id: string) {
  const conflictIndex = state.operations.findIndex(
    (operation) => operation.id === id && operation.status === 'conflict',
  )
  const conflict = state.operations[conflictIndex]
  if (!conflict) return
  if (conflict.kind === 'create') {
    invalidateCachedListItems(state, conflict.listId)
    state.operations = state.operations.filter(
      (operation) =>
        operation.id !== conflict.id &&
        (operation.kind === 'create' || operation.item.id !== conflict.id),
    )
  } else {
    const laterUpdates = state.operations
      .slice(conflictIndex + 1)
      .filter(
        (operation): operation is Extract<OfflineOperation, { kind: 'update' }> =>
          operation.kind === 'update' && operation.item.id === conflict.item.id,
      )
    if (laterUpdates.length === 0) {
      invalidateCachedListItems(state, conflict.item.listId)
    } else {
      for (const operation of laterUpdates) operation.rebase = true
    }
    state.operations = state.operations.filter((operation) => operation.id !== id)
  }
}

export async function discardConflict(id: string) {
  await updateState((state) => discardConflictFromState(state, id))
  dispatchOfflineChanged()
  if (typeof window !== 'undefined')
    window.dispatchEvent(new Event('girdra-offline-conflict-discarded'))
}

export async function bindOfflineOwner(owner: string | null): Promise<void> {
  const normalizedOwner = owner?.trim().toLowerCase() ?? ''
  await serialize(async () => {
    if (normalizedOwner === activeOwner) return
    const hadOwner = Boolean(activeOwner)
    if (hadOwner) {
      try {
        await deleteVaultIfOwned()
      } catch (cause) {
        if (!(cause instanceof OfflineVaultLockedError)) throw cause
      }
    }
    activeOwner = normalizedOwner
    resetSessionKey()
    completedCreateItems.clear()
  })
  dispatchOfflineChanged()
}

export function currentOfflineOwner(): string {
  return activeOwner
}

async function deleteVaultIfOwned(): Promise<void> {
  if (typeof indexedDB === 'undefined') return
  await withVaultLock(deleteOwnedVaultRecord)
}

async function deleteOwnedVaultRecord(): Promise<void> {
  const db = await database()
  try {
    await new Promise<void>((resolve, reject) => {
      const transaction = db.transaction(STORE, 'readwrite')
      const store = transaction.objectStore(STORE)
      const request = store.get(STATE_ID)
      let failure: Error | null = null
      request.onsuccess = () => {
        const record = request.result as VaultRecord | undefined
        if (!record) return
        if (!sessionKeyId || record.keyId !== sessionKeyId) {
          failure = new OfflineVaultLockedError(record.keyId ?? 'unclaimed')
          transaction.abort()
          return
        }
        const deletion = store.delete(STATE_ID)
        deletion.onerror = () => {
          failure = deletion.error
          transaction.abort()
        }
      }
      request.onerror = () => {
        failure = request.error
        transaction.abort()
      }
      transaction.oncomplete = () => resolve()
      transaction.onabort = () => reject(failure ?? transaction.error)
      transaction.onerror = () => reject(failure ?? transaction.error)
    })
  } finally {
    db.close()
  }
}

export async function recoverLockedOfflineVault(): Promise<void> {
  if (!activeOwner)
    throw new Error('Une session Girdra est requise pour recréer le coffre hors ligne.')
  if (typeof navigator !== 'undefined' && !navigator.onLine)
    throw new Error('Une connexion réseau est requise pour recréer le coffre hors ligne.')
  if (typeof indexedDB === 'undefined') throw new Error('Le stockage hors ligne est indisponible.')
  await serialize(async () => {
    await new Promise<void>((resolve, reject) => {
      const request = indexedDB.deleteDatabase(DATABASE)
      request.onsuccess = () => resolve()
      request.onerror = () => reject(request.error)
      request.onblocked = () => reject(new OfflineVaultLockedError(sessionKeyId ?? 'other-tab'))
    })
    resetSessionKey()
    completedCreateItems.clear()
  })
  dispatchOfflineChanged()
}

export async function clearOfflineData(): Promise<void> {
  await serialize(async () => {
    try {
      await deleteVaultIfOwned()
    } catch (cause) {
      if (!(cause instanceof OfflineVaultLockedError)) throw cause
    } finally {
      resetSessionKey()
      activeOwner = ''
      completedCreateItems.clear()
    }
  })
  dispatchOfflineChanged()
}

export function dispatchOfflineChanged() {
  if (typeof window !== 'undefined') window.dispatchEvent(new Event('girdra-offline-changed'))
}
