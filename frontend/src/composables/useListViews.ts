import { computed, getCurrentInstance, onBeforeUnmount, ref, watch, type Ref } from 'vue'
import { api, ApiError, type SavedView } from '@/lib/api'
import { useAuth } from '@/composables/useAuth'
import { activeViewTemplates, adaptTemplateState, TEMPLATE_LOCATION } from '@/lib/viewTemplates'
import {
  builtinViewId,
  cloneState,
  configurationFromState,
  defaultTabId,
  defaultViewState,
  duplicateName,
  isBuiltinViewId,
  legacyDensity,
  listViewTabs,
  savedStateKey,
  stateFromConfiguration,
  viewListId,
  type ViewKind,
  type ViewState,
  type ViewTab,
} from '@/lib/listViews'

const AUTOSAVE_KEY = 'girdra-list-view-autosave'
const AUTOSAVE_DELAY_MS = 700
/** Durée d'affichage d'un message (« Vue enregistrée. ») avant qu'il ne s'efface. */
const NOTICE_MS = 4000
const VIEW_DOMAIN = 'follow_up_list'

/** État de l'enregistrement automatique, affiché à la place de « Vue modifiée ». */
export type AutosaveStatus = 'idle' | 'pending' | 'saving' | 'saved' | 'error'

function readAutosave(): Record<string, boolean> {
  try {
    const value = JSON.parse(localStorage.getItem(AUTOSAVE_KEY) ?? '{}') as unknown
    return value && typeof value === 'object' ? (value as Record<string, boolean>) : {}
  } catch {
    return {}
  }
}

function writeAutosave(value: Record<string, boolean>) {
  try {
    localStorage.setItem(AUTOSAVE_KEY, JSON.stringify(value))
  } catch {
    // Autosave is a convenience: without storage it simply stays off.
  }
}

type SaveBody = Omit<SavedView, 'id' | 'ownerId' | 'archivedAt'> & { id?: string }

const bodyFromView = (view: SavedView): SaveBody => ({
  name: view.name,
  domain: view.domain,
  filters: view.filters ?? {},
  sort: view.sort ?? '',
  groupBy: view.groupBy ?? '',
  density: view.density,
  ...(view.configuration && { configuration: view.configuration }),
  ...(view.location && { location: view.location }),
  ...(view.pinned !== undefined && { pinned: view.pinned }),
  ...(view.protected !== undefined && { protected: view.protected }),
  ...(view.default !== undefined && { default: view.default }),
  ...(view.icon !== undefined && { icon: view.icon }),
  ...(view.order !== undefined && { order: view.order }),
  version: view.version,
})

/**
 * State of the views bar of one list: tabs, active view, unsaved changes and the
 * save / autosave / revert flow. Filtering and sorting stay in `lib/listViews`.
 *
 * Unsaved changes of a view are kept as a draft while another view is open, so changing
 * tab never discards them. Writes of views are serialized: each one reads the latest
 * version of the view, so a change made while a save is running is sent next, never with a
 * stale version.
 */
export function useListViews(
  listId: Ref<string>,
  requestedViewId: Ref<string>,
  /** Seules des vues de la liste sont partagées au membre : pas de vue intégrée. */
  viewsOnly: Ref<boolean> = ref(false),
) {
  const savedViews = ref<SavedView[]>([])
  const activeId = ref('')
  const state = ref<ViewState>(defaultViewState('list'))
  const baseline = ref<ViewState>(defaultViewState('list'))
  /** Unsaved states of the views that are not open, by view id. */
  const drafts = ref<Record<string, ViewState>>({})
  const search = ref('')
  const notice = ref('')
  const busy = ref(false)
  const autosaveStatus = ref<AutosaveStatus>('idle')
  const autosaveIds = ref<Record<string, boolean>>(readAutosave())
  let autosaveTimer: ReturnType<typeof setTimeout> | undefined
  let noticeTimer: ReturnType<typeof setTimeout> | undefined
  let writes: Promise<unknown> = Promise.resolve()
  let loadGeneration = 0
  let pendingLoad: { listId: string; promise: Promise<void> } | undefined

  const tabs = computed<ViewTab[]>(() =>
    listViewTabs(listId.value, savedViews.value, { builtin: !viewsOnly.value }),
  )
  const activeTab = computed(() => tabs.value.find((tab) => tab.id === activeId.value))
  /** A filter still being edited (no value yet) changes nothing and does not modify the view. */
  const dirty = computed(() => savedStateKey(state.value) !== savedStateKey(baseline.value))
  const isProtected = computed(() => Boolean(activeTab.value?.protected))
  // Un membre consulte les vues de ce qui lui est partagé : il ne les enregistre pas.
  const { isAdmin } = useAuth()
  const canSaveTab = (tab?: ViewTab) =>
    Boolean(isAdmin.value && tab && !tab.builtin && !tab.protected && tab.view)
  const canSave = computed(() => canSaveTab(activeTab.value))
  /** Only a view that can be saved autosaves: a protected or built-in view never does. */
  const autosave = computed(() => canSave.value && Boolean(autosaveIds.value[activeId.value]))
  /** Views with unsaved changes, the open one included, for the marker of their tab. */
  const modifiedIds = computed(() => [
    ...Object.keys(drafts.value).filter((id) => id !== activeId.value),
    ...(dirty.value ? [activeId.value] : []),
  ])

  watch(notice, (message) => {
    if (noticeTimer) clearTimeout(noticeTimer)
    noticeTimer = message
      ? setTimeout(() => {
          if (notice.value === message) notice.value = ''
        }, NOTICE_MS)
      : undefined
  })

  function stateOf(tab: ViewTab): ViewState {
    if (tab.view)
      return stateFromConfiguration(tab.view.configuration) ?? defaultViewState(tab.kind)
    return defaultViewState(tab.kind)
  }

  /** Keeps the changes of the open view: sent now when it autosaves, else kept as a draft. */
  function stash() {
    const id = activeId.value
    const wasPending = Boolean(autosaveTimer)
    cancelAutosave()
    if (!id || !dirty.value) {
      if (id) delete drafts.value[id]
      return
    }
    const snapshot = cloneState(state.value)
    drafts.value = { ...drafts.value, [id]: snapshot }
    if (autosave.value || wasPending) void persist(id, snapshot, { silent: true })
  }

  function open(id: string) {
    const tab = tabs.value.find((entry) => entry.id === id) ?? tabs.value[0]
    if (!tab) return
    // Reselecting the open view keeps its changes.
    if (tab.id === activeId.value) return
    stash()
    activeId.value = tab.id
    baseline.value = cloneState(stateOf(tab))
    const draft = drafts.value[tab.id]
    state.value = cloneState(draft ?? baseline.value)
    search.value = ''
    notice.value = ''
    autosaveStatus.value = 'idle'
  }

  function resolveViewId(id: string): string | undefined {
    const direct = tabs.value.find((tab) => tab.id === id)
    if (direct) return direct.id

    const legacy = /^builtin:(list|board|table):(.+)$/.exec(id)
    if (legacy && legacy[2] === listId.value)
      return tabs.value.find((tab) => tab.standard && tab.kind === legacy[1])?.id
    // L'adresse raccourcie (`view=board`) désigne la vue standard, à défaut la vue intégrée.
    const standard = /^house:install:(.+):(list|board|table)$/.exec(id)
    if (standard && standard[1] === listId.value)
      return tabs.value.find(
        (tab) => tab.id === builtinViewId(standard[2] as 'list' | 'board' | 'table', listId.value),
      )?.id
    return undefined
  }

  function openInitialView() {
    open(resolveViewId(requestedViewId.value) ?? defaultTabId(tabs.value))
  }

  async function load() {
    const requestedListId = listId.value
    if (pendingLoad?.listId === requestedListId) return pendingLoad.promise
    const generation = ++loadGeneration
    const promise = (async () => {
      let initializationFailed = false
      try {
        if (isAdmin.value) await api.ensureStandardViews(requestedListId)
      } catch {
        initializationFailed = true
      }
      const loaded = ((await api.listSavedViews()) ?? []).filter(Boolean)
      if (generation !== loadGeneration || requestedListId !== listId.value) return
      savedViews.value = loaded
      drafts.value = {}
      activeId.value = ''
      openInitialView()
      if (initializationFailed) notice.value = 'Impossible d’initialiser les vues standard.'
    })()
    pendingLoad = { listId: requestedListId, promise }
    try {
      await promise
    } finally {
      if (pendingLoad?.promise === promise) pendingLoad = undefined
    }
  }

  async function reload(message: string) {
    try {
      savedViews.value = ((await api.listSavedViews()) ?? []).filter(Boolean)
      notice.value = message
    } catch {
      notice.value = 'Impossible de recharger les vues.'
    }
  }

  function replace(view: SavedView) {
    savedViews.value = savedViews.value.some((entry) => entry.id === view.id)
      ? savedViews.value.map((entry) => (entry.id === view.id ? view : entry))
      : [...savedViews.value, view]
  }

  /**
   * Runs a view write after the previous ones, so it always sends the latest version; a
   * version conflict reloads the views instead of overwriting. Resolves to false on failure.
   */
  function guarded(action: () => Promise<void>, failure: string): Promise<boolean> {
    const run = async () => {
      busy.value = true
      try {
        await action()
        return true
      } catch (cause) {
        if (cause instanceof ApiError && cause.status === 409) {
          await reload('La vue a été modifiée ailleurs. Les vues ont été rechargées.')
          if (!tabs.value.some((tab) => tab.id === activeId.value)) {
            activeId.value = ''
            openInitialView()
          }
        } else {
          // La raison donnée par le serveur suit le message, pour savoir quoi corriger.
          notice.value = cause instanceof ApiError ? `${failure} ${cause.message}` : failure
        }
        return false
      } finally {
        busy.value = false
      }
    }
    const next = writes.then(run, run)
    writes = next
    return next
  }

  function newViewBody(name: string, viewState: ViewState, extra: Partial<SaveBody> = {}) {
    return {
      name: name.trim(),
      domain: VIEW_DOMAIN,
      filters: {},
      sort: '',
      groupBy: viewState.groupBy,
      density: legacyDensity(viewState.density),
      configuration: configurationFromState(listId.value, viewState),
      location: { level: 'list' as const, id: listId.value },
      ...extra,
    }
  }

  async function createView(name: string, kind: ViewKind, pinned: boolean) {
    await guarded(async () => {
      const created = await api.createSavedView(
        newViewBody(name, defaultViewState(kind), {
          pinned,
          order: savedViews.value.length + 1,
        }),
      )
      replace(created)
      open(created.id)
      notice.value = 'Vue ajoutée.'
    }, 'Impossible d’ajouter cette vue.')
  }

  /** The changes move to the new view: the view they were made on goes back to its saved state. */
  async function saveAsNew(name: string) {
    const snapshot = cloneState(state.value)
    await guarded(async () => {
      const created = await api.createSavedView(
        newViewBody(name, snapshot, { order: savedViews.value.length + 1 }),
      )
      replace(created)
      cancelAutosave()
      state.value = cloneState(baseline.value)
      open(created.id)
      notice.value = 'Vue enregistrée.'
    }, 'Impossible d’enregistrer cette vue.')
  }

  /** Number of view saves queued or running: a change is re-sent only once they are done. */
  let queuedSaves = 0

  /**
   * Saves `snapshot` as the configuration of view `id`, with its latest version. The view and its
   * list are read from the saved view itself: the list may have changed since the change was made.
   */
  function persist(id: string, snapshot: ViewState, options: { silent?: boolean } = {}) {
    if (options.silent && id === activeId.value) autosaveStatus.value = 'saving'
    queuedSaves += 1
    return guarded(async () => {
      const view = savedViews.value.find((entry) => entry.id === id)
      if (!view || view.protected || view.archivedAt || isBuiltinViewId(id)) return
      const updated = await api.updateSavedView(view.id, {
        ...bodyFromView(view),
        groupBy: snapshot.groupBy,
        density: legacyDensity(snapshot.density),
        configuration: configurationFromState(viewListId(view) || listId.value, snapshot),
      })
      replace(updated)
      const key = savedStateKey(snapshot)
      if (id === activeId.value) {
        baseline.value = cloneState(snapshot)
        if (options.silent) autosaveStatus.value = 'saved'
        else notice.value = 'Vue enregistrée.'
      }
      if (drafts.value[id] && savedStateKey(drafts.value[id]) === key) delete drafts.value[id]
    }, 'Impossible d’enregistrer cette vue.').then((ok) => {
      queuedSaves -= 1
      if (!ok && options.silent && id === activeId.value) autosaveStatus.value = 'error'
      // A change made while this save was running is sent next.
      if (!queuedSaves && id === activeId.value && autosave.value && dirty.value) scheduleAutosave()
      return ok
    })
  }

  async function save() {
    if (!canSave.value) return
    cancelAutosave()
    await persist(activeId.value, cloneState(state.value))
  }

  function revert() {
    cancelAutosave()
    state.value = cloneState(baseline.value)
    delete drafts.value[activeId.value]
    notice.value = 'Modifications annulées.'
  }

  function setAutosaveFor(id: string, enabled: boolean) {
    autosaveIds.value = { ...autosaveIds.value, [id]: enabled }
    writeAutosave(autosaveIds.value)
    if (id !== activeId.value) {
      const draft = drafts.value[id]
      if (enabled && draft) void persist(id, cloneState(draft), { silent: true })
      return
    }
    autosaveStatus.value = 'idle'
    if (enabled && dirty.value) scheduleAutosave()
    else if (!enabled) cancelAutosave()
  }
  const setAutosave = (enabled: boolean) => setAutosaveFor(activeId.value, enabled)
  /** Views whose changes are saved automatically, for their tab menu. */
  const autosaveViewIds = computed(() =>
    Object.entries(autosaveIds.value)
      .filter(([, enabled]) => enabled)
      .map(([id]) => id),
  )

  function cancelAutosave() {
    if (autosaveTimer) clearTimeout(autosaveTimer)
    autosaveTimer = undefined
    if (autosaveStatus.value === 'pending') autosaveStatus.value = 'idle'
  }

  function scheduleAutosave() {
    if (autosaveTimer) clearTimeout(autosaveTimer)
    autosaveStatus.value = 'pending'
    autosaveTimer = setTimeout(() => {
      autosaveTimer = undefined
      if (autosave.value && dirty.value)
        void persist(activeId.value, cloneState(state.value), { silent: true })
      else if (autosaveStatus.value === 'pending') autosaveStatus.value = 'idle'
    }, AUTOSAVE_DELAY_MS)
  }

  /** Sends at once a change still waiting for its autosave delay (list closed or changed). */
  function flushAutosave() {
    if (!autosaveTimer) return
    cancelAutosave()
    // The pending timer proves the view autosaves, even if the list has just changed.
    if (dirty.value) void persist(activeId.value, cloneState(state.value), { silent: true })
  }

  watch(
    state,
    () => {
      if (autosave.value && dirty.value) scheduleAutosave()
      else if (!dirty.value) cancelAutosave()
    },
    { deep: true },
  )

  async function patchView(id: string, patch: Partial<SaveBody>, message: string) {
    if (!savedViews.value.some((entry) => entry.id === id)) return
    await guarded(async () => {
      // Read inside the write: a save that ran before has changed the version.
      const view = savedViews.value.find((entry) => entry.id === id)
      if (!view) return
      replace(await api.updateSavedView(view.id, { ...bodyFromView(view), ...patch }))
      // Setting a default releases the previous one server-side.
      if (patch.default) await reload(message)
      else notice.value = message
    }, 'Impossible de modifier cette vue.')
  }

  const rename = (id: string, name: string) =>
    name.trim() ? patchView(id, { name: name.trim() }, 'Vue renommée.') : Promise.resolve()
  const togglePinned = (id: string) => {
    const view = savedViews.value.find((entry) => entry.id === id)
    return patchView(
      id,
      { pinned: !view?.pinned },
      view?.pinned ? 'Vue désépinglée.' : 'Vue épinglée.',
    )
  }
  const toggleProtected = (id: string) => {
    const view = savedViews.value.find((entry) => entry.id === id)
    return patchView(
      id,
      { protected: !view?.protected },
      view?.protected ? 'Protection retirée.' : 'Vue protégée.',
    )
  }
  const toggleDefault = (id: string) => {
    const view = savedViews.value.find((entry) => entry.id === id)
    return patchView(
      id,
      { default: !view?.default },
      view?.default ? 'Vue par défaut retirée.' : 'Vue par défaut définie.',
    )
  }
  const setIcon = (id: string, icon: string) => patchView(id, { icon }, 'Icône modifiée.')

  async function duplicate(id: string) {
    const tab = tabs.value.find((entry) => entry.id === id)
    if (!tab) return
    await guarded(async () => {
      const source = stateOf(tab)
      const created = await api.createSavedView(
        newViewBody(duplicateName(tab.name), source, {
          pinned: tab.pinned && !tab.builtin,
          order: savedViews.value.length + 1,
        }),
      )
      replace(created)
      open(created.id)
      notice.value = 'Vue dupliquée.'
    }, 'Impossible de dupliquer cette vue.')
  }

  /** Modèles de vue enregistrés, proposés à l'ajout d'une vue dans n'importe quelle liste. */
  const templates = computed(() => activeViewTemplates(savedViews.value))

  /** État de la vue tel qu'il s'affiche, modifications en cours comprises. */
  function snapshotOf(id: string): ViewState | undefined {
    const tab = tabs.value.find((entry) => entry.id === id)
    if (!tab) return undefined
    return cloneState(id === activeId.value ? state.value : stateOf(tab))
  }

  /** Enregistre la vue telle qu'elle s'affiche (modifications en cours comprises) comme modèle. */
  async function saveAsTemplate(id: string, name: string) {
    const snapshot = snapshotOf(id)
    if (!snapshot) return false
    return guarded(async () => {
      const created = await api.createSavedView(
        newViewBody(name, snapshot, { location: TEMPLATE_LOCATION, pinned: false }),
      )
      replace(created)
      notice.value = `Modèle « ${created.name} » enregistré : ajoutez-le depuis « Ajouter une vue ».`
    }, 'Impossible d’enregistrer ce modèle de vue.')
  }

  /**
   * Crée dans la liste courante une vue copiée d'un modèle. Les champs personnalisés sont
   * retrouvés par nom et type, les statuts par nom ; ce qui manque est retiré et signalé.
   */
  async function createFromTemplate(
    templateId: string,
    name: string,
    pinned: boolean,
    statuses: string[],
  ) {
    const template = savedViews.value.find((view) => view.id === templateId)
    const source = stateFromConfiguration(template?.configuration)
    if (!template || !source) return false
    return guarded(async () => {
      const sourceListId = template.configuration?.listIds?.[0] ?? ''
      const [sourceFields, targetFields] = await Promise.all([
        sourceListId ? api.listOrganizationFields(sourceListId).catch(() => []) : [],
        api.listOrganizationFields(listId.value),
      ])
      const adapted = adaptTemplateState(source, {
        sourceFields: sourceFields ?? [],
        targetFields: targetFields ?? [],
        targetStatuses: statuses,
      })
      const created = await api.createSavedView(
        newViewBody(name, adapted.state, { pinned, order: savedViews.value.length + 1 }),
      )
      replace(created)
      open(created.id)
      notice.value = adapted.dropped.length
        ? `Vue ajoutée depuis le modèle, sans : ${adapted.dropped.join(', ')}.`
        : 'Vue ajoutée depuis le modèle.'
    }, 'Impossible d’ajouter une vue depuis ce modèle.')
  }

  async function removeTemplate(id: string) {
    await guarded(async () => {
      const template = savedViews.value.find((view) => view.id === id)
      if (!template) return
      await api.archiveSavedView(template.id, template.version)
      savedViews.value = savedViews.value.filter((view) => view.id !== id)
      notice.value = 'Modèle de vue supprimé.'
    }, 'Impossible de supprimer ce modèle de vue.')
  }

  /** Reorders persisted tabs of the same pinned group by `direction` places; orders are renumbered. */
  async function move(id: string, direction: number) {
    const current = tabs.value.find((tab) => tab.id === id)
    const own = tabs.value.filter(
      (tab) => !tab.builtin && tab.view && tab.pinned === current?.pinned,
    )
    const index = own.findIndex((tab) => tab.id === id)
    const target = own[index + direction]
    const currentOwn = own[index]
    if (!currentOwn?.view || !target?.view) return
    const order = own.map((tab) => tab.id)
    order.splice(index, 1)
    order.splice(index + direction, 0, id)
    await guarded(async () => {
      for (const [position, viewId] of order.entries()) {
        const view = savedViews.value.find((entry) => entry.id === viewId)
        if (view && (view.order ?? 0) !== position + 1)
          replace(
            await api.updateSavedView(view.id, { ...bodyFromView(view), order: position + 1 }),
          )
      }
      notice.value = 'Vue déplacée.'
    }, 'Impossible de déplacer cette vue.')
  }

  async function moveToStart(id: string) {
    const current = tabs.value.find((tab) => tab.id === id)
    const own = tabs.value.filter(
      (tab) => !tab.builtin && tab.view && tab.pinned === current?.pinned,
    )
    const index = own.findIndex((tab) => tab.id === id)
    if (index <= 0) return
    const order = own.map((tab) => tab.id)
    order.splice(index, 1)
    order.unshift(id)
    await guarded(async () => {
      for (const [position, viewId] of order.entries()) {
        const view = savedViews.value.find((entry) => entry.id === viewId)
        if (view && (view.order ?? 0) !== position + 1)
          replace(
            await api.updateSavedView(view.id, { ...bodyFromView(view), order: position + 1 }),
          )
      }
      notice.value = 'Vue déplacée en première position.'
    }, 'Impossible de déplacer la vue.')
  }

  async function remove(id: string) {
    if (!savedViews.value.some((entry) => entry.id === id)) return
    await guarded(async () => {
      const view = savedViews.value.find((entry) => entry.id === id)
      if (!view) return
      await api.archiveSavedView(view.id, view.version)
      savedViews.value = savedViews.value.filter((entry) => entry.id !== id)
      delete drafts.value[id]
      if (activeId.value === id) {
        cancelAutosave()
        activeId.value = ''
        open(defaultTabId(tabs.value))
      }
      notice.value = 'Vue supprimée.'
    }, 'Impossible de supprimer cette vue.')
  }

  watch(listId, () => {
    flushAutosave()
    void load()
  })
  watch(requestedViewId, (id) => {
    const resolved = id ? resolveViewId(id) : undefined
    if (resolved && resolved !== activeId.value) open(resolved)
  })
  if (getCurrentInstance())
    onBeforeUnmount(() => {
      // Leaving the list must not lose a change still waiting for its autosave.
      flushAutosave()
      if (noticeTimer) clearTimeout(noticeTimer)
    })

  return {
    savedViews,
    tabs,
    activeId,
    activeTab,
    state,
    search,
    notice,
    busy,
    dirty,
    canSave,
    isProtected,
    autosave,
    autosaveStatus,
    modifiedIds,
    load,
    open,
    createView,
    saveAsNew,
    save,
    revert,
    setAutosave,
    setAutosaveFor,
    autosaveViewIds,
    rename,
    togglePinned,
    toggleProtected,
    toggleDefault,
    setIcon,
    duplicate,
    templates,
    snapshotOf,
    saveAsTemplate,
    createFromTemplate,
    removeTemplate,
    move,
    moveToStart,
    remove,
    isBuiltin: isBuiltinViewId,
    builtinViewId,
  }
}
