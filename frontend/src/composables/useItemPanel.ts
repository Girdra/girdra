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

export type SaveState = 'idle' | 'saving' | 'saved' | 'queued' | 'error'

const AUTOSAVE_DELAY_MS = 700

/** Ce qui s'enregistre : tout le reste de l'élément ne change pas depuis le panneau. */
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
 * Panneau d'un élément : brouillon enregistré tout seul après une courte pause, état
 * d'enregistrement (en cours, réussi, erreur, conflit de version), mode d'ouverture choisi
 * dans le menu et lien `?item=` (partageable, retour du navigateur). Un conflit 409 garde le
 * brouillon : la personne choisit de recharger la version du serveur ou de garder la sienne.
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
  /** Mode choisi dans « Ouvrir dans », pour l'élément ouvert seulement. */
  const modeOverride = ref<ItemOpenMode | ''>('')
  let baseline = ''
  let openedFromLink = ''
  let timer: ReturnType<typeof setTimeout> | undefined
  let saving = false
  let resuming = false
  let openGeneration = 0

  const busy = computed(() => state.value === 'saving')
  const dirty = computed(() => (draft.value ? snapshotOf(draft.value) !== baseline : false))
  /** Éléments de la liste de l'élément ouvert : parent, enfants. */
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
   * L'élément ouvert est dans l'adresse (`?item=TASK-12`, à défaut son identifiant) : lien
   * partageable, retour du navigateur.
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

    // La fiche s'ouvre tout de suite avec la liste allégée ; la description arrive ensuite
    // (en lecture seule d'ici là) et se fond dans le brouillon sans écraser ses modifications.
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
        // Hors ligne : la fiche reste ouverte sans description et n'en enverra aucune.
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
      error.value = 'Le titre est obligatoire.'
      return
    }
    const sent = snapshotOf(current)
    saving = true
    state.value = 'saving'
    error.value = ''
    try {
      const saved = await api.saveOrganizationItem(current, {
        title: current.title.trim(),
        // Un item de liste allégée n'a pas lu sa description : le serveur garde la sienne.
        ...(current.syncSnapshotPartial ? {} : { description: current.description ?? '' }),
        status: current.status,
        type: current.type,
        dueAt: current.dueAt ?? null,
        fields: current.fields ?? {},
        showPullRequestBadge: current.showPullRequestBadge ?? true,
        // absentes : le serveur garde celles qu'il connaît ; jamais un effacement implicite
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
        // rien n'a changé pendant l'envoi : le brouillon reprend la réponse ; sinon seule la version avance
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
            // La lecture a échoué : le brouillon reste en attente, sans succès simulé.
          }
        }
        state.value = 'error'
        error.value = 'Impossible de synchroniser cet élément. Réessayez.'
      } else {
        state.value = 'error'
        error.value = 'Impossible d’enregistrer cet élément. Réessayez.'
      }
    } finally {
      saving = false
    }
  }

  /** Rebase le brouillon sur la dernière lecture canonique de la liste. */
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
      error.value = 'Modification en conflit. Consultez le bandeau de synchronisation.'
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
      // Ne pas annoncer un succès tant que la version confirmée par le serveur n’est pas relue.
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
        // Une seule reprise par événement `online` ; aucune boucle de retry hors ligne.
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

  /** Enregistre ce qui attend encore, puis ferme le panneau. */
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

  /** Ouvre l'élément du lien (`?item=`), une seule fois par élément demandé. */
  function openRequested() {
    const wanted = String(route.query.item ?? '')
    if (!wanted) {
      openGeneration++
      // retour du navigateur : l'adresse n'a plus d'élément, le panneau se referme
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
