import type { OrganizationItem } from '@/lib/api'
import type { EncryptedItemSnapshot, EncryptedItemStorage } from './engine'

const DATABASE_PREFIX = 'girdra-encrypted-item-cache'
const DATABASE_VERSION = 2
const STORE_NAME = 'items'
const STATE_STORE_NAME = 'syncState'
const KEY_DERIVATION_INFO = new TextEncoder().encode('girdra-sync-item-cache-v1')
const STATE_RECORD_ID = 'cursor'

type StoredItem = {
  id: string
  version: number
  salt: ArrayBuffer
  iv: ArrayBuffer
  ciphertext: ArrayBuffer
}

type StoredSyncState = {
  id: string
  salt: ArrayBuffer
  iv: ArrayBuffer
  ciphertext: ArrayBuffer
}

export type IndexedDbItemStorageOptions = {
  ownerId: string
  workspaceId: string
}

/**
 * IndexedDB adapter for the sync cache. Owner/workspace are part of the database
 * name and authenticated as AAD; item fields are only stored inside ciphertext.
 */
export class IndexedDbItemStorage implements EncryptedItemStorage {
  private readonly databaseName: string

  constructor({ ownerId, workspaceId }: IndexedDbItemStorageOptions) {
    if (!ownerId || !workspaceId) throw new Error('Owner and workspace are required.')
    this.databaseName = [
      DATABASE_PREFIX,
      `v${DATABASE_VERSION}`,
      encodeURIComponent(JSON.stringify([ownerId, workspaceId])),
    ].join('-')
  }

  async load(key: CryptoKey): Promise<EncryptedItemSnapshot> {
    const database = await this.openDatabase()
    try {
      const { records, state } = await this.readSnapshot(database)
      const items: OrganizationItem[] = []
      try {
        if (!state && records.length > 0) {
          await this.clearRecords(database)
          return { items: [], cursor: 0 }
        }
        for (const record of records) items.push(await this.decrypt(record, key))
        const cursor = state ? await this.decryptCursor(state, key) : 0
        return { items, cursor }
      } catch {
        await this.clearRecords(database)
        throw new Error('Encrypted item cache could not be decrypted; the cache was cleared.')
      }
    } finally {
      database.close()
    }
  }

  async save(items: OrganizationItem[], key: CryptoKey, cursor: number): Promise<void> {
    if (!Number.isSafeInteger(cursor) || cursor < 0)
      throw new Error('The encrypted item cache cursor must be a non-negative safe integer.')

    const database = await this.openDatabase()
    try {
      const [records, state] = await Promise.all([
        Promise.all(items.map((item) => this.encrypt(item, key))),
        this.encryptCursor(cursor, key),
      ])
      await new Promise<void>((resolve, reject) => {
        const transaction = database.transaction([STORE_NAME, STATE_STORE_NAME], 'readwrite')
        const store = transaction.objectStore(STORE_NAME)
        const stateStore = transaction.objectStore(STATE_STORE_NAME)
        store.clear()
        stateStore.clear()
        for (const record of records) store.put(record)
        stateStore.put(state)
        transaction.oncomplete = () => resolve()
        transaction.onerror = () =>
          reject(transaction.error ?? new Error('IndexedDB write failed.'))
        transaction.onabort = () =>
          reject(transaction.error ?? new Error('IndexedDB write aborted.'))
      })
    } finally {
      database.close()
    }
  }

  private async encrypt(item: OrganizationItem, rootKey: CryptoKey): Promise<StoredItem> {
    const salt = crypto.getRandomValues(new Uint8Array(32))
    const iv = crypto.getRandomValues(new Uint8Array(12))
    const key = await this.deriveKey(rootKey, salt.buffer)
    const aad = this.additionalData(item.id, item.version)
    const { attachments: _attachments, ...itemWithoutAttachments } = item as OrganizationItem & {
      attachments?: unknown
    }
    const plaintext = new TextEncoder().encode(JSON.stringify(itemWithoutAttachments))
    const ciphertext = await crypto.subtle.encrypt(
      { name: 'AES-GCM', iv: iv.buffer, additionalData: aad, tagLength: 128 },
      key,
      plaintext,
    )
    return {
      id: item.id,
      version: item.version,
      salt: salt.buffer,
      iv: iv.buffer,
      ciphertext,
    }
  }

  private async decrypt(record: StoredItem, rootKey: CryptoKey): Promise<OrganizationItem> {
    if (
      !record ||
      typeof record.id !== 'string' ||
      !Number.isInteger(record.version) ||
      !(record.salt instanceof ArrayBuffer) ||
      !(record.iv instanceof ArrayBuffer) ||
      !(record.ciphertext instanceof ArrayBuffer) ||
      record.salt.byteLength !== 32 ||
      record.iv.byteLength !== 12
    ) {
      throw new Error('Invalid encrypted item record.')
    }
    const key = await this.deriveKey(rootKey, record.salt)
    const plaintext = await crypto.subtle.decrypt(
      {
        name: 'AES-GCM',
        iv: record.iv,
        additionalData: this.additionalData(record.id, record.version),
        tagLength: 128,
      },
      key,
      record.ciphertext,
    )
    const item: unknown = JSON.parse(new TextDecoder().decode(plaintext))
    if (
      !item ||
      typeof item !== 'object' ||
      (item as OrganizationItem).id !== record.id ||
      (item as OrganizationItem).version !== record.version
    ) {
      throw new Error('Encrypted item metadata did not match.')
    }
    return item as OrganizationItem
  }

  private async encryptCursor(cursor: number, rootKey: CryptoKey): Promise<StoredSyncState> {
    const salt = crypto.getRandomValues(new Uint8Array(32))
    const iv = crypto.getRandomValues(new Uint8Array(12))
    const key = await this.deriveKey(rootKey, salt.buffer)
    const ciphertext = await crypto.subtle.encrypt(
      {
        name: 'AES-GCM',
        iv: iv.buffer,
        additionalData: this.additionalData(STATE_RECORD_ID, 1),
        tagLength: 128,
      },
      key,
      new TextEncoder().encode(JSON.stringify({ cursor })),
    )

    return { id: STATE_RECORD_ID, salt: salt.buffer, iv: iv.buffer, ciphertext }
  }

  private async decryptCursor(state: StoredSyncState, rootKey: CryptoKey): Promise<number> {
    if (
      state.id !== STATE_RECORD_ID ||
      !(state.salt instanceof ArrayBuffer) ||
      !(state.iv instanceof ArrayBuffer) ||
      !(state.ciphertext instanceof ArrayBuffer) ||
      state.salt.byteLength !== 32 ||
      state.iv.byteLength !== 12
    ) {
      throw new Error('Invalid encrypted sync state.')
    }

    const key = await this.deriveKey(rootKey, state.salt)
    const plaintext = await crypto.subtle.decrypt(
      {
        name: 'AES-GCM',
        iv: state.iv,
        additionalData: this.additionalData(STATE_RECORD_ID, 1),
        tagLength: 128,
      },
      key,
      state.ciphertext,
    )
    const value: unknown = JSON.parse(new TextDecoder().decode(plaintext))
    if (
      !value ||
      typeof value !== 'object' ||
      !Number.isSafeInteger((value as { cursor?: unknown }).cursor) ||
      (value as { cursor: number }).cursor < 0
    ) {
      throw new Error('Invalid encrypted sync cursor.')
    }

    return (value as { cursor: number }).cursor
  }

  private deriveKey(rootKey: CryptoKey, salt: BufferSource): Promise<CryptoKey> {
    if (rootKey.algorithm.name !== 'HKDF' || !rootKey.usages.includes('deriveKey')) {
      throw new Error('The in-memory root key must be an HKDF key with deriveKey usage.')
    }
    return crypto.subtle.deriveKey(
      { name: 'HKDF', hash: 'SHA-256', salt, info: KEY_DERIVATION_INFO },
      rootKey,
      { name: 'AES-GCM', length: 256 },
      false,
      ['encrypt', 'decrypt'],
    )
  }

  private additionalData(itemId: string, version: number): ArrayBuffer {
    return new TextEncoder().encode(
      JSON.stringify([this.databaseName, itemId, version, DATABASE_VERSION]),
    ).buffer as ArrayBuffer
  }

  private openDatabase(): Promise<IDBDatabase> {
    return new Promise((resolve, reject) => {
      const request = indexedDB.open(this.databaseName, DATABASE_VERSION)
      request.onupgradeneeded = () => {
        if (!request.result.objectStoreNames.contains(STORE_NAME))
          request.result.createObjectStore(STORE_NAME, { keyPath: 'id' })
        if (!request.result.objectStoreNames.contains(STATE_STORE_NAME))
          request.result.createObjectStore(STATE_STORE_NAME, { keyPath: 'id' })
      }
      request.onsuccess = () => resolve(request.result)
      request.onerror = () => reject(request.error ?? new Error('Could not open item cache.'))
      request.onblocked = () => reject(new Error('Opening the item cache was blocked.'))
    })
  }

  private clearRecords(database: IDBDatabase): Promise<void> {
    return new Promise((resolve, reject) => {
      const transaction = database.transaction([STORE_NAME, STATE_STORE_NAME], 'readwrite')
      transaction.objectStore(STORE_NAME).clear()
      transaction.objectStore(STATE_STORE_NAME).clear()
      transaction.oncomplete = () => resolve()
      transaction.onerror = () =>
        reject(transaction.error ?? new Error('Could not clear item cache.'))
      transaction.onabort = () =>
        reject(transaction.error ?? new Error('Clearing item cache was aborted.'))
    })
  }

  private readSnapshot(
    database: IDBDatabase,
  ): Promise<{ records: StoredItem[]; state: StoredSyncState | undefined }> {
    return new Promise((resolve, reject) => {
      const transaction = database.transaction([STORE_NAME, STATE_STORE_NAME], 'readonly')
      const itemRequest = transaction.objectStore(STORE_NAME).getAll()
      const stateRequest = transaction.objectStore(STATE_STORE_NAME).get(STATE_RECORD_ID)
      let records: StoredItem[] = []
      let state: StoredSyncState | undefined
      itemRequest.onsuccess = () => {
        records = itemRequest.result as StoredItem[]
      }
      stateRequest.onsuccess = () => {
        state = stateRequest.result as StoredSyncState | undefined
      }
      transaction.oncomplete = () => resolve({ records, state })
      transaction.onerror = () =>
        reject(transaction.error ?? new Error('Could not read encrypted item cache.'))
      transaction.onabort = () =>
        reject(transaction.error ?? new Error('Reading encrypted item cache was aborted.'))
    })
  }
}
