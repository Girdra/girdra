import { computed, onScopeDispose, ref, watch, type Ref } from 'vue'
import { fieldValueFrom } from '@/lib/customFields'
import type { Router, RouteLocationNormalizedLoaded } from 'vue-router'
import {
  api,
  ApiError,
  getOrganizationItem,
  type CustomValue,
  type ItemOpenMode,
  type OrganizationField,
  type OrganizationItem,
} from '@/lib/api'
import { itemParam, matchesItemParam } from '@/lib/locations'
import { upsertItemById } from '@/lib/itemCollection'
import { offlineItemSyncStatus } from '@/pwa/offlineStore'
import { t } from '@/i18n'

export type SaveState = 'idle' | 'saving' | 'saved' | 'queued' | 'error'

const AUTOSAVE_DELAY_MS = 700

/** What gets saved: the rest of the item does not change from the panel. */
const snapshotOf = (item: OrganizationItem) =>
  JSON.stringify({
    title: item.title,
    description: item.description ?? '',
    status: item.status ?? '',
    type: item.type,
    dueAt: item.dueAt ?? '',
    owner: item.owner ?? '',
    assignees: item.assignees ?? [],
    fields: item.fields ?? {},
    showPullRequestBadge: item.showPullRequestBadge ?? true,
    checklists: item.checklists ?? [],
  })

/**
 * Panel of an item: draft saved automatically after a short pause, save state (running, done,
 * error, version conflict), opening mode chosen in the menu and `?item=` link (can be shared, works
 * with the back button). A 409 conflict keeps the draft: the person chooses to reload the server
 * version or to keep theirs.
 */
export function useItemPanel(deps: {
  route: RouteLocationNormalizedLoaded
  router: Router
  items: Ref<Record<string, OrganizationItem[]>>
  selectedItemId: Ref<string>
  selectedListId: Ref<string>
  reload?: (silent?: boolean) => Promise<void>
  watchRoute?: boolean
  canSyncQuery?: () => boolean
}) {
  const { route, router, items, selectedItemId, selectedListId } = deps
  const draft = ref<OrganizationItem | null>(null)
  const state = ref<SaveState>('idle')
  const error = ref('')
  const isOpen = computed(() => Boolean(draft.value))
  /** Mode chosen in “Open in”, for the open item only. */
  const modeOverride = ref<ItemOpenMode | ''>('')
  let baseline = ''
  let openedFromLink = ''
  let timer: ReturnType<typeof setTimeout> | undefined
  let saving = false
  let resuming = false
  let openGeneration = 0

  const busy = computed(() => state.value === 'saving')
  const dirty = computed(() => (draft.value ? snapshotOf(draft.value) !== baseline : false))
  /** Items of the list of the open item: parent, children. */
  const siblings = computed(() => (draft.value ? (items.value[draft.value.listId] ?? []) : []))
  const parent = computed(() =>
    draft.value?.parentId
      ? siblings.value.find((item) => item.id === draft.value!.parentId)
      : undefined,
  )
  const children = computed(() =>
    draft.value ? siblings.value.filter((item) => item.parentId === draft.value!.id) : [],
  )

  /**
   * The open item is in the address (`?item=TASK-12`, otherwise its id): link that can be shared,
   * works with the back button.
   */
  function syncQuery(item?: OrganizationItem) {
    if (deps.canSyncQuery && !deps.canSyncQuery()) return
    const value = item ? itemParam(item) : undefined
    if (String(route.query.item ?? '') === (value ?? '')) return
    void router.replace({ query: { ...route.query, item: value } })
  }

  function load(item: OrganizationItem) {
    draft.value = { ...item, fields: { ...item.fields } }
    baseline = snapshotOf(item)
    state.value = item.offlinePending ? 'queued' : 'idle'
    error.value = ''
  }

  function mergeRemote(latest: OrganizationItem) {
    const current = draft.value
    if (!current || current.id !== latest.id || latest.version < current.version) return
    if (!dirty.value) {
      load(latest)
      return
    }

    const base = JSON.parse(baseline) as Record<string, unknown>
    const local = JSON.parse(snapshotOf(current)) as Record<string, unknown>
    const remote = JSON.parse(snapshotOf(latest)) as Record<string, unknown>
    const merged = { ...remote }
    for (const key of Object.keys(local)) {
      if (key === 'fields') continue
      if (
        JSON.stringify(local[key]) !== JSON.stringify(base[key]) &&
        JSON.stringify(remote[key]) === JSON.stringify(base[key])
      ) {
        merged[key] = local[key]
      }
    }

    const baseFields = (base.fields ?? {}) as Record<string, unknown>
    const localFields = (local.fields ?? {}) as Record<string, unknown>
    const remoteFields = (remote.fields ?? {}) as Record<string, unknown>
    const mergedFields = { ...remoteFields }
    for (const key of new Set([...Object.keys(baseFields), ...Object.keys(localFields)])) {
      if (
        JSON.stringify(localFields[key]) !== JSON.stringify(baseFields[key]) &&
        JSON.stringify(remoteFields[key]) === JSON.stringify(baseFields[key])
      ) {
        if (key in localFields) mergedFields[key] = localFields[key]
        else delete mergedFields[key]
      }
    }
    merged.fields = mergedFields
    baseline = snapshotOf(latest)
    draft.value = { ...latest, ...merged, fields: mergedFields } as OrganizationItem
    state.value = 'idle'
    error.value = ''
    schedule()
  }

  function openItem(item: OrganizationItem) {
    if (draft.value && draft.value.id !== item.id && dirty.value) void save()
    clearTimeout(timer)
    const generation = ++openGeneration
    selectedItemId.value = item.id
    if (!item.syncSnapshotPartial) {
      load(item)
      syncQuery(item)
      return
    }

    // The panel opens right away with the light list; the description arrives later (read only
    // until then) and merges into the draft without overwriting its changes.
    load(item)
    syncQuery(item)
    return getOrganizationItem(item.id)
      .then((loaded) => {
        if (generation !== openGeneration || selectedItemId.value !== item.id) return
        const current = (items.value[loaded.listId] ?? []).find((entry) => entry.id === loaded.id)
        const canonical =
          current &&
          (current.localWritePending || current.offlinePending || current.version > loaded.version)
            ? current
            : loaded
        if (canonical !== current) items.value = upsertItemById(items.value, canonical)
        if (!canonical.syncSnapshotPartial) mergeRemote(canonical)
      })
      .catch(() => {
        // Offline: the panel stays open without a description and will not send any.
      })
  }

  function setField(field: OrganizationField, raw: string) {
    if (!draft.value) return
    const fields = { ...draft.value.fields }
    if (!raw) delete fields[field.id]
    else if (field.type === 'relation') {
      try {
        const relation = JSON.parse(raw) as CustomValue['relation']
        if (!relation?.domain || !relation.id) return
        fields[field.id] = { type: 'relation', relation }
      } catch {
        return
      }
    } else {
      const value = fieldValueFrom(field, field.type === 'checkbox' ? raw === 'true' : raw)
      if (value === undefined) return
      if (value === null) delete fields[field.id]
      else fields[field.id] = value
    }
    draft.value = { ...draft.value, fields }
  }

  async function save(conflictRetries = 0) {
    clearTimeout(timer)
    const current = draft.value
    if (!current || saving || !dirty.value) return
    if (!current.title.trim()) {
      state.value = 'error'
      error.value = t('panel.titleRequired')
      return
    }
    const sent = snapshotOf(current)
    saving = true
    state.value = 'saving'
    error.value = ''
    try {
      const saved = await api.saveOrganizationItem(current, {
        title: current.title.trim(),
        // An item from a light list has not read its description: the server keeps its own.
        ...(current.syncSnapshotPartial ? {} : { description: current.description ?? '' }),
        status: current.status,
        type: current.type,
        dueAt: current.dueAt ?? null,
        fields: current.fields ?? {},
        showPullRequestBadge: current.showPullRequestBadge ?? true,
        // absent: the server keeps those it knows; never an implicit deletion
        ...(current.checklists ? { checklists: current.checklists } : {}),
      })
      items.value = {
        ...items.value,
        [saved.listId]: (items.value[saved.listId] ?? []).map((item) => {
          if (item.id !== saved.id) return item
          return item.version <= saved.version ? saved : item
        }),
      }
      if (draft.value?.id === saved.id) {
        const currentItem = (items.value[saved.listId] ?? []).find((item) => item.id === saved.id)
        const canonical = currentItem && currentItem.version > saved.version ? currentItem : saved
        baseline = snapshotOf(canonical)
        // nothing changed during the request: the draft takes the response; otherwise only the
        // version moves on
        draft.value =
          snapshotOf(draft.value) === sent
            ? { ...canonical, fields: { ...canonical.fields } }
            : { ...draft.value, version: canonical.version }
      }
      state.value = saved.offlinePending ? 'queued' : 'saved'
    } catch (cause) {
      if (cause instanceof ApiError && cause.status === 409) {
        if (conflictRetries < 1) {
          try {
            await deps.reload?.(true)
            const latest = (items.value[current.listId] ?? []).find(
              (item) => item.id === current.id,
            )
            if (latest) {
              mergeRemote(latest)
              state.value = 'idle'
              saving = false
              await save(conflictRetries + 1)
              return
            }
          } catch {
            // The read failed: the draft stays pending, without a simulated success.
          }
        }
        state.value = 'error'
        error.value = t('panel.syncFailed')
      } else {
        state.value = 'error'
        error.value = t('panel.itemSaveFailed')
      }
    } finally {
      saving = false
    }
  }

  /** Rebases the draft on the last canonical read of the list. */
  function refresh() {
    const current = draft.value
    if (!current) return
    const latest = (items.value[current.listId] ?? []).find((item) => item.id === current.id)
    if (
      latest &&
      (latest.version > current.version ||
        (latest.version === current.version &&
          current.syncSnapshotPartial === true &&
          latest.syncSnapshotPartial !== true))
    )
      mergeRemote(latest)
  }

  function schedule() {
    clearTimeout(timer)
    if (!dirty.value) return
    timer = setTimeout(() => void save(), AUTOSAVE_DELAY_MS)
  }
  const onOfflineItemRemapped = (event: Event) => {
    const detail = (event as CustomEvent<{ temporaryId: string; item: OrganizationItem }>).detail
    const current = draft.value
    if (!current || current.id !== detail.temporaryId) return
    const remapped = {
      ...current,
      id: detail.item.id,
      version: detail.item.version,
      offlinePending: true,
    }
    draft.value = remapped
    selectedItemId.value = detail.item.id
    syncQuery(remapped)
  }
  async function reconcileQueuedSave() {
    const current = draft.value
    if (!current || state.value !== 'queued') return
    const status = await offlineItemSyncStatus(current.id).catch(() => null)
    if (status === 'pending') return
    if (status === 'conflict') {
      state.value = 'error'
      error.value = t('panel.conflict')
      return
    }
    try {
      await deps.reload?.(true)
      const latest = (items.value[current.listId] ?? []).find((item) => item.id === current.id)
      if (latest && !latest.offlinePending) {
        load(latest)
        state.value = 'saved'
      }
    } catch {
      // Do not announce a success until the version confirmed by the server has been read again.
    }
  }
  const onOfflineSyncComplete = () => void reconcileQueuedSave()
  if (typeof window !== 'undefined') {
    window.addEventListener('girdra-offline-item-remapped', onOfflineItemRemapped)
    window.addEventListener('girdra-offline-sync-complete', onOfflineSyncComplete)
  }
  const resumeWhenOnline = () => {
    if (resuming || !draft.value || !dirty.value || state.value !== 'error') return
    resuming = true
    void (async () => {
      try {
        await deps.reload?.(true)
        refresh()
        if (dirty.value) {
          state.value = 'idle'
          await save()
        }
      } catch {
        // A single retry per `online` event; no retry loop while offline.
      } finally {
        resuming = false
      }
    })()
  }
  if (typeof window !== 'undefined') window.addEventListener('online', resumeWhenOnline)
  watch(draft, schedule, { deep: true })
  onScopeDispose(() => {
    clearTimeout(timer)
    if (typeof window !== 'undefined') window.removeEventListener('online', resumeWhenOnline)
    if (typeof window !== 'undefined')
      window.removeEventListener('girdra-offline-sync-complete', onOfflineSyncComplete)
    if (typeof window !== 'undefined')
      window.removeEventListener('girdra-offline-item-remapped', onOfflineItemRemapped)
  })

  /** Saves what is still pending, then closes the panel. */
  async function closeItem() {
    openGeneration++
    if (dirty.value) await save()
    clearTimeout(timer)
    draft.value = null
    error.value = ''
    state.value = 'idle'
    modeOverride.value = ''
    openedFromLink = ''
    syncQuery(undefined)
  }

  /** Opens the item of the link (`?item=`), once per requested item. */
  function openRequested() {
    const wanted = String(route.query.item ?? '')
    if (!wanted) {
      openGeneration++
      // back button: the address no longer has an item, the panel closes
      if (draft.value) {
        draft.value = null
        modeOverride.value = ''
      }
      openedFromLink = ''
      return
    }
    if (wanted === openedFromLink || (draft.value && matchesItemParam(draft.value, wanted))) return
    const found = Object.values(items.value)
      .flat()
      .find((item) => matchesItemParam(item, wanted))
    if (!found) return
    openedFromLink = wanted
    selectedListId.value = found.listId
    openItem(found)
  }
  if (deps.watchRoute !== false) watch(() => route.query.item, openRequested)

  return {
    draft,
    state,
    error,
    busy,
    dirty,
    isOpen,
    parent,
    children,
    modeOverride,
    openItem,
    closeItem,
    setField,
    save,
    refresh,
    openRequested,
  }
}
