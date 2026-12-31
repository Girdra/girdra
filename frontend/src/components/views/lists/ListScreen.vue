<script setup lang="ts">
import { computed, effectScope, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import HierarchyDialog, { type HierarchyDetails } from '@/components/layout/HierarchyDialog.vue'
import Button from '@/components/ui/Button.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import MotionSwitch from '@/components/ui/MotionSwitch.vue'
import NameDialog from '@/components/ui/NameDialog.vue'
import AddViewModal from '@/components/views/lists/AddViewModal.vue'
import BoardView from '@/components/views/lists/BoardView.vue'
import FieldDialog from '@/components/views/lists/FieldDialog.vue'
import ItemDetailCard from '@/components/views/lists/ItemDetailCard.vue'
import ItemPanel from '@/components/views/lists/ItemPanel.vue'
import ListBulkBar from '@/components/views/lists/ListBulkBar.vue'
import ListHeader from '@/components/views/lists/ListHeader.vue'
import ListCalendar from '@/components/views/lists/ListCalendar.vue'
import ListCards from '@/components/views/lists/ListCards.vue'
import ListRows from '@/components/views/lists/ListRows.vue'
import QuickAddForm from '@/components/views/lists/QuickAddForm.vue'
import ListFieldsModal from '@/components/views/lists/ListFieldsModal.vue'
import ListSettingsModal from '@/components/views/lists/ListSettingsModal.vue'
import { useMediaQuery } from '@/composables/useMediaQuery'
import ListTable from '@/components/views/lists/ListTable.vue'
import ParentDialog from '@/components/views/lists/ParentDialog.vue'
import { useFieldCreation } from '@/composables/useFieldCreation'
import { useItemActions } from '@/composables/useItemActions'
import { useListItemMenu } from '@/composables/useListItemMenu'
import { useListViewBar } from '@/composables/useListViewBar'
import { useItemNotifications } from '@/composables/useItemNotifications'
import { useItemPanelHost, type ItemPanelSession } from '@/composables/itemPanelHost'
import { useItemPanel } from '@/composables/useItemPanel'
import { provideListContext } from '@/composables/useListContext'
import { useListData } from '@/composables/useListData'
import { useListEnrichment } from '@/composables/useListEnrichment'
import { createRenderedItems } from '@/composables/useRenderedItems'
import { useListSortable } from '@/composables/useListSortable'
import { canEdit } from '@/lib/access'
import { useAuth } from '@/composables/useAuth'
import type { useListViews } from '@/composables/useListViews'
import { useProductivityPreferences } from '@/composables/useProductivityPreferences'
import { useSelection } from '@/composables/useSelection'
import { useShortcuts } from '@/composables/useShortcuts'
import { useQuickAdd } from '@/composables/useQuickAdd'
import { useListCommands } from '@/composables/useListCommands'
import { useTaskTypes } from '@/composables/useTaskTypes'
import { useToast } from '@/composables/useToast'
import { useWorkspace } from '@/composables/useWorkspace'
import { LIVE_UPDATE, type LiveUpdateEvent } from '@/composables/useLiveUpdates'
import {
  api,
  type CustomValue,
  type ItemBulkChanges,
  type ItemOpenMode,
  type OrganizationField,
  type OrganizationItem,
  type OrganizationList,
} from '@/lib/api'
import { parentChoices } from '@/lib/hierarchy'
import { normalizeItem } from '@/lib/itemData'
import { markSummaryItems } from '@/lib/itemCollection'
import { breadcrumbForList } from '@/lib/workspace'
import { activeFilterCount, itemTitle, toggleHeaderSort } from '@/lib/listViews'
import { fieldValueFrom } from '@/lib/customFields'
import { buildViewCsv, downloadViewCsv, exportFilename } from '@/lib/viewCsv'
import { templateSummary } from '@/lib/viewTemplates'
import { sourcePath } from '@/lib/sourceLinks'
import { typeChoices as mergeTypeChoices } from '@/lib/taskTypes'

/**
 * Écran d'une liste : barre de vues, contrôles, ajout rapide, contenu selon le type de vue,
 * panneau d'un élément et réglages. Les vues (tableau, lignes, cartes, calendrier, board) affichent ;
 * cet écran porte les services et les leur met à disposition (`provideListContext`).
 */
const props = defineProps<{
  list: OrganizationList
  dashboards: Awaited<ReturnType<typeof api.listProductivityDashboards>>
  views: ReturnType<typeof useListViews>
  reload: (silent?: boolean) => Promise<void>
  syncItemsAuthoritative?: boolean
}>()
const lists = defineModel<OrganizationList[]>('lists', { required: true })
const { isAdmin } = useAuth()
const items = defineModel<Record<string, OrganizationItem[]>>('items', { required: true })
const fields = defineModel<OrganizationField[]>('fields', { required: true })
const emit = defineEmits<{ selectList: [id: string] }>()

const route = useRoute()
const router = useRouter()
const workspace = useWorkspace()
const toast = useToast()
const { isFavorite, toggleFavorite, preferences } = useProductivityPreferences()

const activeList = computed(() => props.list)
const selectedListId = ref(props.list.id)
watch(selectedListId, (id) => id !== props.list.id && emit('selectList', id))
const itemNotice = ref('')
const selectedItemId = ref('')
const fieldNotice = ref('')
const {
  savedViews,
  tabs: viewTabs,
  activeId: activeViewId,
  activeTab: activeViewTab,
  state: viewState,
  search,
  notice: viewNotice,
  busy: viewBusy,
  dirty: viewDirty,
  canSave: canSaveView,
  isProtected: viewProtected,
  autosave: viewAutosave,
} = props.views
const views = props.views
const editListOpen = ref(false)
const settingsOpen = ref(false)
const fieldsOpen = ref(false)

const {
  emptyMessage,
  listItems,
  activeItems,
  selectedItem,
  liveFieldList,
  fieldById,
  visibleColumns,
  fieldColumns,
  columnLabel,
  listStatuses,
  readonlyList,
  manualOrder,
  groupedItems,
  boardColumnList,
  statusChoices,
  typeChoices: usedTypes,
} = useListData({
  list: () => props.list,
  items,
  fields,
  selectedListId,
  selectedItemId,
  viewState,
  search,
})

/** Éléments montés par les vues : eux seuls reçoivent badges, liens et pièces jointes. */
const renderedItems = createRenderedItems()
const {
  amountColumns,
  viewTotals,
  attachmentCounts,
  loadAttachmentCounts,
  loadLinkBadges,
  pullRequestsFor,
  linkBadgeFor,
} = useListEnrichment({
  list: () => activeList.value,
  items: () => listItems.value,
  activeItems: () => activeItems.value,
  fields: () => fieldById.value,
  visibleColumns: () => visibleColumns.value,
  view: () => viewState.value,
  selectedListId: () => selectedListId.value,
  selectedItemId: () => selectedItemId.value,
  isAdmin: () => isAdmin.value,
  rendered: () => renderedItems.ids.value,
})

const taskTypes = useTaskTypes()
/** Types proposés : ceux de la configuration, puis les noms libres déjà portés par les éléments. */
const typeChoices = computed(() => mergeTypeChoices(taskTypes.all.value, usedTypes.value))

async function saveListDetails(details: HierarchyDetails) {
  const saved = await workspace.saveList(activeList.value, details)
  if (saved) editListOpen.value = false
}
const listOpenMode = computed<ItemOpenMode>(() => {
  const space = workspace.spaces.value.find((value) => value.id === activeList.value.spaceId)
  return activeList.value.itemOpenMode ?? space?.itemOpenMode ?? 'panel'
})
async function saveListOpenMode(mode: ItemOpenMode) {
  const saved = await workspace.saveList(activeList.value, {
    name: activeList.value.name,
    description: activeList.value.description,
    icon: activeList.value.icon,
    color: activeList.value.color,
    itemOpenMode: mode,
  })
  if (saved) lists.value = lists.value.map((list) => (list.id === saved.id ? saved : list))
}

const editable = (item: OrganizationItem) =>
  !readonlyList.value && !item.sourceRef && canEdit(item) && !item.accessPath
/** Un membre qui ne voit qu'une partie de la liste n'y ajoute que des sous-éléments. */
const canAddToList = computed(
  () => !readonlyList.value && props.list.access !== 'path' && props.list.access !== 'views',
)
const movable = editable

const panelHost = useItemPanelHost()
const panelScope = panelHost ? effectScope(true) : null
let screenActive = true
// La fiche conserve ses données lorsque l’écran de liste est démonté.
const panelItems = panelHost ? ref(items.value) : items
if (panelHost) {
  watch(
    items,
    (value) => {
      panelItems.value = value
    },
    { flush: 'sync' },
  )
  watch(
    panelItems,
    (value) => {
      if (screenActive) items.value = value
    },
    { flush: 'sync' },
  )
}
async function reloadPanelList() {
  if (screenActive) {
    await props.reload(true)
    return
  }
  const listId = panel.draft.value?.listId ?? props.list.id
  const loaded = markSummaryItems(
    (await api.listOrganizationItems(listId, false, { summary: true }))
      .filter(Boolean)
      .map(normalizeItem),
    panelItems.value[listId],
  )
  const existing = new Map((panelItems.value[listId] ?? []).map((item) => [item.id, item]))
  panelItems.value = {
    ...panelItems.value,
    [listId]: loaded.map((item) => {
      const current = existing.get(item.id)
      return current && current.version > item.version ? current : item
    }),
  }
}
const actions = useItemActions({
  items,
  statuses: () => listStatuses.value,
  reload: reloadPanelList,
})
const retainedActions = panelHost
  ? useItemActions({
      items: panelItems,
      statuses: () => listStatuses.value,
      reload: reloadPanelList,
    })
  : actions
const createPanel = () =>
  useItemPanel({
    route,
    router,
    items: panelItems,
    selectedItemId,
    selectedListId,
    reload: reloadPanelList,
    ...(panelHost ? { watchRoute: false, canSyncQuery: () => screenActive } : {}),
  })
const panel = panelScope?.run(createPanel) ?? createPanel()
const panelItemProjection = computed(() => {
  const current = panel.draft.value
  if (!current) return ''
  const latest = (panelItems.value[current.listId] ?? []).find((item) => item.id === current.id)
  return latest
    ? `${latest.id}:${latest.version}:${latest.syncSnapshotPartial ? 'partial' : 'complete'}`
    : ''
})
watch(panelItemProjection, () => panel.refresh(), { flush: 'sync' })
if (panelHost) {
  watch(
    () => route.query.item,
    (wanted) => {
      if (wanted) panel.openRequested()
    },
  )
}
const itemNotifications = useItemNotifications(() => panel.draft.value?.id)
const itemPanelDraft = panel.draft
let liveReloading = false
let liveReloadRequested = false
async function onLiveUpdate(event: Event) {
  const update = (event as CustomEvent<LiveUpdateEvent>).detail
  const draft = panel.draft.value
  const targetListId = draft?.listId ?? props.list.id
  const blockerChangedInAnotherList =
    update.resource === 'item' &&
    update.listId !== targetListId &&
    (!update.workspaceId || update.workspaceId === activeList.value.spaceId)
  if (blockerChangedInAnotherList) loadLinkBadges()
  const relevant =
    update.resync ||
    update.resource === 'unknown' ||
    update.resource === 'workspace' ||
    (update.resource === 'list' && (!update.listId || update.listId === targetListId)) ||
    (update.resource === 'item' && (update.itemId === draft?.id || update.listId === targetListId))
  if (!relevant) return

  if (update.resource === 'item' && (update.stateApplied || props.syncItemsAuthoritative)) {
    if (update.stateApplied && update.itemId === draft?.id) panel.refresh()
    return
  }

  // Les événements SSE sont des invalidations de version, pas des preuves d'une
  // écriture concurrente. L'écho peut arriver après la réponse HTTP : à version
  // égale (ou antérieure), le brouillon a déjà cette sauvegarde.
  const ownOrStaleItemUpdate =
    draft !== null &&
    update.resource === 'item' &&
    update.itemId === draft.id &&
    update.version !== undefined &&
    update.version <= draft.version
  if (ownOrStaleItemUpdate) return
  if (liveReloading) {
    liveReloadRequested = true
    return
  }
  liveReloading = true
  try {
    do {
      liveReloadRequested = false
      await props.reload(true)
      if (panel.draft.value) panel.refresh()
    } while (liveReloadRequested)
  } finally {
    liveReloading = false
  }
}
if (typeof window !== 'undefined') {
  window.addEventListener(LIVE_UPDATE, onLiveUpdate)
  onBeforeUnmount(() => window.removeEventListener(LIVE_UPDATE, onLiveUpdate))
}
// Sur téléphone l'élément s'ouvre toujours en plein écran ; un tableau devient des cartes.
const narrow = useMediaQuery('(max-width: 767px)')
const openMode = computed<ItemOpenMode>(() =>
  narrow.value ? 'fullscreen' : panel.modeOverride.value || listOpenMode.value,
)

function changeField(item: OrganizationItem, field: OrganizationField, value: CustomValue | null) {
  fieldNotice.value = ''
  void actions.setField(item, field.id, value)
}
const { newFieldOpen, newFieldBusy, newFieldError, createField } = useFieldCreation({
  list: () => props.list,
  fields,
  viewState,
})

const {
  itemMenu,
  renamingId,
  pickingDueId,
  subitemParent,
  parentTarget,
  endEdit,
  addSubitem,
  chooseParent,
} = useListItemMenu({
  actions,
  panel,
  router,
  list: () => props.list,
  lists: () => lists.value,
  fields: () => fields.value,
  items: () => listItems.value,
  openMode,
  readonlyList,
  typeChoices,
  notice: (message) => {
    itemNotice.value = message
  },
})

/** Emplacement de la liste, puis du parent : montré en tête du panneau. */
const panelCrumbs = computed(() =>
  breadcrumbForList(workspace.tree.value, props.list.id).map((crumb) => ({
    label: crumb.label,
    ...(crumb.kind === 'list' ? { to: `/listes?listId=${crumb.id}` } : {}),
  })),
)
const panelPosition = computed(() => ({
  index: displayOrder.value.findIndex((item) => item.id === itemPanelDraft.value?.id),
  total: displayOrder.value.length,
}))
function stepPanel(delta: -1 | 1) {
  const ordered = displayOrder.value
  const index = panelPosition.value.index
  const target = index < 0 ? (delta > 0 ? 0 : ordered.length - 1) : index + delta
  const next = ordered[target]
  if (next) panel.openItem(next)
}
async function addPanelChild(title: string) {
  if (!itemPanelDraft.value) return false
  const created = await (screenActive ? actions : retainedActions).createChild(
    itemPanelDraft.value,
    title,
  )
  panel.refresh()
  return Boolean(created)
}
async function changeParent(parentId: string) {
  await chooseParent(parentId)
  panel.refresh()
}
async function restorePanelItem() {
  if (itemPanelDraft.value)
    await (screenActive ? actions : retainedActions).restore(itemPanelDraft.value)
  panel.refresh()
}

provideListContext({
  editable,
  statuses: listStatuses,
  fields: liveFieldList,
  selectedItemId,
  renamingId,
  pickingDueId,
  endEdit,
  open: panel.openItem,
  rename: (item, title) => void actions.rename(item, title),
  setStatus: (item, status) => void actions.setStatus(item, status),
  setDueDay: (item, day) => void actions.setDueDay(item, day),
  changeField,
  invalidField: (message) => {
    fieldNotice.value = message
  },
  menuFor: itemMenu.entriesFor,
  runMenu: (item, id) => void itemMenu.run(item, id),
  pullRequestsFor,
  linkBadgeFor,
  reportRendered: renderedItems.report,
})

/** Ordre d'affichage des éléments : sert aux flèches pour passer d'un élément au suivant. */
const displayOrder = computed(() =>
  viewState.value.kind === 'list'
    ? groupedItems.value.flatMap((group) => group.items)
    : activeItems.value,
)
async function stepSelection(delta: 1 | -1) {
  const ordered = displayOrder.value
  if (!ordered.length) return
  const index = ordered.findIndex((item) => item.id === selectedItemId.value)
  const target = index < 0 ? (delta > 0 ? 0 : ordered.length - 1) : index + delta
  const next = ordered[Math.min(Math.max(target, 0), ordered.length - 1)]!
  selectedItemId.value = next.id
  await nextTick()
  document.querySelector<HTMLElement>(`[data-dnd-id="${CSS.escape(next.id)}"]`)?.focus()
}
useShortcuts(
  () => {
    const current = selectedItem.value
    const move = {
      'item.next': () => void stepSelection(1),
      'item.previous': () => void stepSelection(-1),
      ...(selection.count.value ? { close: selection.clear } : {}),
    }
    if (!current) return move
    return {
      ...move,
      'item.open': () => void itemMenu.run(current, 'open'),
      'item.rename': () => void itemMenu.run(current, 'rename'),
      'item.duplicate': () => void itemMenu.run(current, 'duplicate'),
      'item.copy-link': () => void itemMenu.run(current, 'copy-link'),
      'item.archive': () => void itemMenu.run(current, 'archive'),
    }
  },
  () => preferences.value.shortcutsEnabled,
)

const selection = useSelection()
function moveBoardItem(
  item: OrganizationItem,
  status: string,
  index: number,
  column: OrganizationItem[],
) {
  if (item.sourceRef) return
  void actions.place(item, status, index, column)
}
function moveItems(
  moving: OrganizationItem[],
  value: string,
  index: number,
  siblings: OrganizationItem[],
) {
  if (moving.some((item) => item.sourceRef)) return
  const groupBy = viewState.value.groupBy
  const changes: ItemBulkChanges = {}
  if (groupBy === 'status') changes.status = value
  else if (groupBy === 'type') changes.type = value
  else if (groupBy === 'dueAt') changes.dueAt = value ? `${value}T00:00:00Z` : null
  const before = siblings[index - 1]?.order
  const after = siblings[index]?.order
  let base = before ?? 0
  let delta = 1024
  let rebalance = false
  if (before === undefined && after !== undefined) {
    delta = Math.floor(after / (moving.length + 1))
    if (delta < 1) rebalance = true
    else base = 0
  } else if (before !== undefined && after !== undefined) {
    delta = Math.floor((after - before) / (moving.length + 1))
    if (delta < 1) rebalance = true
  }
  let orders: Record<string, number>
  if (rebalance) {
    const reordered = [...siblings]
    reordered.splice(index, 0, ...moving)
    orders = Object.fromEntries(reordered.map((item, position) => [item.id, (position + 1) * 1024]))
  } else {
    orders = Object.fromEntries(
      moving.map((item, offset) => [item.id, base + delta * (offset + 1)]),
    )
  }
  void actions.bulkUpdate(moving, changes, orders)
}
function openBoardItem(id: string) {
  const item = activeItems.value.find((entry) => entry.id === id)
  if (item) panel.openItem(item)
}
function setBoardShowEmpty(show: boolean) {
  viewState.value.showEmptyColumns = show
}
const listSortable = useListSortable({
  groups: groupedItems,
  listItems,
  viewState,
  manualOrder,
  editable: movable,
  dragIds: (id) => {
    const item = listItems.value.find((entry) => entry.id === id)
    if (!item || item.sourceRef || !selection.selected.value.has(id)) return [id]
    return activeItems.value
      .filter((entry) => selection.selected.value.has(entry.id) && editable(entry))
      .map((entry) => entry.id)
  },
  move: moveItems,
  setParent: (children, parentId) => {
    void (async () => {
      for (const child of children) await actions.setParent(child, parentId || undefined)
    })()
  },
})
const {
  quickAddTitle,
  quickAddType,
  quickAddPrefix,
  addingItem,
  quickAddItem,
  addToColumn,
  addToColumnAtTop,
  createCommandItem,
} = useQuickAdd({
  list: () => props.list,
  items,
  selectedItemId,
  actions,
  notice: itemNotice,
})
const commandCreateOpen = ref(false)
let resolveCommandCreate: ((title?: string) => void) | undefined
function requestCommandItem(type: string) {
  commandCreateOpen.value = true
  return new Promise<OrganizationItem | undefined>((resolve) => {
    resolveCommandCreate = (title) => {
      resolveCommandCreate = undefined
      if (!title) {
        resolve(undefined)
        return
      }
      void createCommandItem(type, title).then(resolve)
    }
  })
}
function closeCommandCreate() {
  commandCreateOpen.value = false
  resolveCommandCreate?.()
  resolveCommandCreate = undefined
}
function submitCommandCreate(title: string) {
  commandCreateOpen.value = false
  resolveCommandCreate?.(title)
  resolveCommandCreate = undefined
}
const listCommands = useListCommands({
  list: () => props.list,
  views,
  createItem: requestCommandItem,
  openItem: panel.openItem,
  defaultItemType: async () => {
    await taskTypes.load()
    return (
      taskTypes.active.value.find((type) => type.defaultForLists)?.name ??
      typeChoices.value[0] ??
      'task'
    )
  },
  allowCreate: () => props.list.id !== 'system:flux-financiers',
})

/** Clic sur un en-tête : croissant, puis décroissant, puis retour à l'ordre de la liste. */
function sortBy(field: string) {
  viewState.value = { ...viewState.value, sorts: toggleHeaderSort(viewState.value.sorts, field) }
}
function clearFilters() {
  viewState.value = { ...viewState.value, filters: [], hideClosed: false }
  search.value = ''
}
const displayIds = computed(() => displayOrder.value.map((item) => item.id))
const selectedItems = computed(() =>
  activeItems.value.filter((item) => selection.selected.value.has(item.id)),
)
const bulkBusy = ref(false)
watch(displayIds, (ids) => selection.retain(ids))
async function bulk(work: (item: OrganizationItem) => Promise<unknown>) {
  bulkBusy.value = true
  actions.notice.value = ''
  try {
    for (const item of [...selectedItems.value]) {
      await work(item)
      if (actions.notice.value) break
    }
  } finally {
    bulkBusy.value = false
  }
}
async function bulkField(fieldId: string, raw: string | boolean | CustomValue | null) {
  const standard: Partial<ItemBulkChanges> = {}
  if (fieldId === 'title') standard.title = String(raw ?? '')
  else if (fieldId === 'description') standard.description = String(raw ?? '')
  else if (fieldId === 'status') standard.status = String(raw)
  else if (fieldId === 'type') standard.type = String(raw)
  else if (fieldId === 'dueAt') standard.dueAt = String(raw) || null
  else if (fieldId === 'owner') standard.owner = String(raw ?? '')
  if (Object.keys(standard).length) {
    await actions.bulkUpdate(selectedItems.value, standard)
    return
  }
  const field = fieldById.value.get(fieldId)
  if (!field) return
  const value = raw === null ? null : typeof raw === 'object' ? raw : fieldValueFrom(field, raw)
  if (value === undefined) {
    fieldNotice.value = `La valeur saisie pour « ${field.name} » n’est pas valide.`
    return
  }
  await actions.bulkUpdate(selectedItems.value, { fields: { [field.id]: value } })
}
const bulkDetach = () =>
  bulk((item) => (item.parentId ? actions.setParent(item) : Promise.resolve()))
async function bulkArchive() {
  const archived: OrganizationItem[] = []
  await bulk(async (item) => {
    const done = await actions.archive(item)
    if (done) archived.push(done)
  })
  selection.clear()
  if (archived.length)
    toast.undoable(
      `${archived.length} élément${archived.length > 1 ? 's' : ''} archivé${archived.length > 1 ? 's' : ''}.`,
      () => void Promise.all(archived.map((item) => actions.restore(item))),
    )
}
const addInGroup = (key: string, title: string) =>
  addToColumn(viewState.value.groupBy === 'status' ? key : '', title)

/**
 * `?add=1` place le focus sur l'ajout rapide ; `?configure=…` ouvre le réglage demandé (arborescence) :
 * `fields` affiche les champs existants de la liste, pas seulement le formulaire d'un nouveau champ.
 */
function applyRouteIntent() {
  const { add, configure } = route.query
  if (!add && !configure) return
  if (configure === 'templates') return void router.push('/parametres/modeles')
  if (add) void nextTick(() => document.getElementById('quick-add-title')?.focus())
  if (configure === 'statuses') settingsOpen.value = true
  else if (configure === 'fields') fieldsOpen.value = true
  else if (configure === 'views') addViewOpen.value = true
  void router.replace({ query: { ...route.query, add: undefined, configure: undefined } })
}
watch(() => [route.query.add, route.query.configure], applyRouteIntent)

const { addViewOpen, saveAsNewOpen, createViewFromBar, saveAsNewView, copyViewLink } =
  useListViewBar({ views, route, router, selectedListId })

/** Vue à enregistrer comme modèle, le temps de lui donner un nom. */
const templateSource = ref<{ id: string; name: string; summary: string[] } | null>(null)
const templateError = ref('')
function openSaveTemplate(id: string) {
  const tab = views.tabs.value.find((entry) => entry.id === id)
  const snapshot = views.snapshotOf(id)
  if (!tab || !snapshot) return
  templateError.value = ''
  templateSource.value = {
    id,
    name: `${tab.name} · ${activeList.value.name}`,
    summary: templateSummary(snapshot, columnLabel),
  }
}
/** Depuis « Ajouter une vue » : la vue affichée devient le modèle. */
function saveCurrentAsTemplate() {
  addViewOpen.value = false
  if (activeViewId.value) openSaveTemplate(activeViewId.value)
}
async function saveTemplate(name: string) {
  const source = templateSource.value
  if (!source) return
  templateError.value = ''
  if (await views.saveAsTemplate(source.id, name)) templateSource.value = null
  else templateError.value = viewNotice.value || 'Impossible d’enregistrer ce modèle de vue.'
}
async function createViewFromTemplate(templateId: string, name: string, pinned: boolean) {
  const statuses = listStatuses.value.map((status) => status.name)
  if (await views.createFromTemplate(templateId, name, pinned, statuses)) addViewOpen.value = false
}

function exportCurrentView() {
  const columns = visibleColumns.value
  const csv = buildViewCsv(activeItems.value, columns, columnLabel, liveFieldList.value)
  downloadViewCsv(csv, exportFilename(activeList.value.name, activeViewTab.value?.name ?? 'vue'))
}

if (panelHost && panelScope) {
  const session: ItemPanelSession = {
    panel,
    mode: openMode,
    statuses: listStatuses,
    fields: liveFieldList,
    types: typeChoices,
    readonly: readonlyList,
    crumbs: panelCrumbs,
    position: panelPosition,
    notifications: itemNotifications.notifications,
    choices: () =>
      itemPanelDraft.value
        ? parentChoices(panelItems.value[itemPanelDraft.value.listId] ?? [], itemPanelDraft.value)
        : [],
    navigate: stepPanel,
    addChild: addPanelChild,
    restore: restorePanelItem,
    chooseParent: async (id) => {
      if (!screenActive && itemPanelDraft.value) {
        await retainedActions.setParent(itemPanelDraft.value, id || undefined)
        await reloadPanelList()
        panel.refresh()
      } else {
        parentTarget.value = itemPanelDraft.value
        await changeParent(id)
      }
    },
    dispose: () => {
      if (!screenActive) {
        window.removeEventListener(LIVE_UPDATE, refreshRetainedPanel)
        if (panel.dirty.value) void panel.save()
        panelScope.stop()
      }
    },
  }
  function refreshRetainedPanel(event: Event) {
    const update = (event as CustomEvent<LiveUpdateEvent>).detail
    const current = panel.draft.value
    if (
      !current ||
      (update.itemId && update.itemId !== current.id && update.listId !== current.listId)
    )
      return
    if (update.resource === 'item' && (update.stateApplied || props.syncItemsAuthoritative)) {
      if (update.stateApplied) panel.refresh()
      return
    }
    void reloadPanelList()
      .then(() => panel.refresh())
      .catch(() => {})
  }
  watch(
    panel.isOpen,
    (open) => {
      if (open) panelHost.activate(session)
      else panelHost.clear(session)
    },
    { flush: 'sync' },
  )
  onBeforeUnmount(() => {
    screenActive = false
    if (panelHost.session.value !== session || openMode.value !== 'panel') {
      panelHost.clear(session)
      session.dispose()
    } else {
      window.addEventListener(LIVE_UPDATE, refreshRetainedPanel)
    }
  })
}
onMounted(() => {
  void taskTypes.load().then(() => {
    const preferred = taskTypes.active.value.find((type) => type.defaultForLists)?.name
    quickAddType.value = preferred ?? typeChoices.value[0] ?? 'task'
  })
  quickAddType.value = typeChoices.value[0] ?? 'task'
  panel.openRequested()
  applyRouteIntent()
})
</script>

<template>
  <div class="space-y-3">
    <ListHeader
      :list="activeList"
      :views="views"
      :statuses="statusChoices"
      :list-statuses="listStatuses.map((status) => status.name)"
      :types="typeChoices"
      :fields="liveFieldList"
      :busy="addingItem || viewBusy"
      @edit-list="editListOpen = true"
      @settings="settingsOpen = true"
      @add-view="addViewOpen = true"
      @save-as-new="saveAsNewOpen = true"
      @save-template="openSaveTemplate"
      @add-field="newFieldOpen = true"
      @copy-link="copyViewLink"
      @export="exportCurrentView"
      @command="listCommands.run"
    />
    <p v-if="itemNotice" role="status" class="text-sm text-muted-foreground">
      {{ itemNotice }}
    </p>
    <p v-if="actions.notice.value || fieldNotice" role="alert" class="text-sm text-destructive">
      {{ actions.notice.value || fieldNotice }}
    </p>

    <HierarchyDialog
      v-if="editListOpen"
      :open="true"
      mode="edit"
      kind="list"
      :initial="{
        name: activeList.name,
        description: activeList.description,
        icon: activeList.icon,
        color: activeList.color,
      }"
      :busy="workspace.busy.value"
      @close="editListOpen = false"
      @submit="saveListDetails"
    />
    <NameDialog
      :open="saveAsNewOpen"
      title="Enregistrer comme nouvelle vue"
      label="Nom de la vue"
      :initial="activeViewTab?.name ?? 'Vue'"
      confirm-label="Enregistrer la vue"
      :busy="viewBusy"
      @close="saveAsNewOpen = false"
      @submit="saveAsNewView"
    />
    <NameDialog
      :open="commandCreateOpen"
      title="Nouvel élément"
      label="Titre de l’élément"
      :initial="''"
      confirm-label="Créer"
      :busy="addingItem"
      @close="closeCommandCreate"
      @submit="submitCommandCreate"
    />
    <NameDialog
      :open="Boolean(templateSource)"
      title="Enregistrer comme modèle de vue"
      label="Nom du modèle"
      :initial="templateSource?.name ?? 'Modèle'"
      description="Le modèle garde les réglages de cette vue, tels qu’ils s’affichent maintenant."
      confirm-label="Enregistrer le modèle"
      :busy="viewBusy"
      :error="templateError"
      @close="templateSource = null"
      @submit="saveTemplate"
    >
      <div class="space-y-2 rounded-md border bg-muted/40 p-3 text-sm">
        <ul class="space-y-1" aria-label="Réglages enregistrés dans le modèle">
          <li v-for="line in templateSource?.summary ?? []" :key="line">{{ line }}</li>
        </ul>
        <p class="text-muted-foreground">
          Pour l’appliquer, dans n’importe quelle liste : « + Vue », puis « Depuis un modèle ». Les
          champs et statuts absents de la liste cible sont retirés et signalés.
        </p>
      </div>
    </NameDialog>
    <AddViewModal
      :open="addViewOpen"
      :busy="viewBusy"
      :templates="views.templates.value"
      @close="addViewOpen = false"
      @create="createViewFromBar"
      @create-from-template="createViewFromTemplate"
      @remove-template="views.removeTemplate"
      @save-current-as-template="saveCurrentAsTemplate"
    />

    <section aria-live="polite" class="space-y-3">
      <div class="flex flex-wrap items-center gap-2">
        <QuickAddForm
          v-if="activeList.id !== 'system:flux-financiers'"
          v-model:title="quickAddTitle"
          v-model:type="quickAddType"
          v-model:prefix="quickAddPrefix"
          :default-prefix="activeList.itemPrefix || 'HS'"
          :types="typeChoices"
          :busy="addingItem"
          class="min-w-0 flex-[1_1_20rem]"
          @submit="quickAddItem"
        />
        <h2 class="sr-only">{{ activeList.name }} — {{ activeViewTab?.name }}</h2>
        <span class="ds-caption shrink-0 text-fg-tertiary max-sm:sr-only"
          >{{ activeItems.length }} résultat(s)</span
        >
      </div>
      <EmptyState
        v-if="!activeItems.length && !listItems.length"
        kind="first-use"
        title="Cette liste est vide"
        :description="emptyMessage"
      />
      <EmptyState
        v-else-if="!activeItems.length"
        kind="empty"
        title="Aucun résultat"
        description="Aucun élément ne correspond à la recherche, aux filtres ou au masquage des éléments terminés."
      >
        <Button
          v-if="activeFilterCount(viewState) || viewState.hideClosed || search"
          size="sm"
          variant="outline"
          @click="clearFilters"
        >
          Effacer filtres et recherche
        </Button>
      </EmptyState>
      <MotionSwitch>
        <ListTable
          v-if="viewState.kind === 'table' && !narrow"
          :items="activeItems"
          :columns="visibleColumns"
          :column-ids="viewState.columns"
          :field-by-id="fieldById"
          :column-label="columnLabel"
          :readonly="readonlyList"
          :sorts="viewState.sorts"
          :totals="viewTotals?.total"
          :group-totals="viewTotals?.groups"
          @add-field="newFieldOpen = true"
          @sort="sortBy"
        />
        <ListCards
          v-else-if="viewState.kind === 'cards' || viewState.kind === 'table'"
          :items="activeItems"
          :column-ids="viewState.columns"
          :field-by-id="fieldById"
        />
        <ListCalendar v-else-if="viewState.kind === 'calendar'" :items="activeItems" />
        <BoardView
          v-else-if="viewState.kind === 'board'"
          :columns="boardColumnList"
          :attachment-counts="attachmentCounts"
          :statuses="listStatuses"
          :manual-order="manualOrder"
          :readonly="readonlyList"
          :movable="movable"
          :selected-id="selectedItemId"
          :link-for="sourcePath"
          :menu-for="itemMenu.entriesFor"
          :renaming-id="renamingId"
          :picking-due-id="pickingDueId"
          :visible-statuses="viewState.visibleStatuses"
          :show-empty="viewState.showEmptyColumns"
          :column-ids="viewState.columns"
          :field-by-id="fieldById"
          @end-edit="endEdit"
          @select="openBoardItem"
          @show-empty="setBoardShowEmpty"
          @move="moveBoardItem"
          @action="(item, id) => itemMenu.run(item, id)"
          @rename="(item, title) => actions.rename(item, title)"
          @due-day="(item, day) => actions.setDueDay(item, day)"
          @add="addToColumnAtTop"
        />
        <ListRows
          v-else-if="viewState.kind === 'list'"
          :groups="groupedItems"
          :all="listItems"
          :attachment-counts="attachmentCounts"
          :sortable="listSortable"
          :column-ids="viewState.columns"
          :density="viewState.density"
          :group-by="viewState.groupBy"
          :amount-column-ids="amountColumns"
          :totals="viewTotals?.total"
          :group-totals="viewTotals?.groups"
          :children-mode="viewState.children"
          :field-columns="fieldColumns"
          :tag-field="liveFieldList.find((field) => field.type === 'tags')"
          :empty-message="emptyMessage"
          :selected="selection.selected.value"
          :can-add="canAddToList"
          @select="(id, range) => selection.toggle(id, displayIds, range)"
          @add="addInGroup"
        />
      </MotionSwitch>
    </section>
    <ListBulkBar
      v-if="selection.count.value"
      :count="selection.count.value"
      :statuses="listStatuses"
      :types="typeChoices"
      :fields="liveFieldList"
      :busy="bulkBusy"
      @apply="bulkField"
      @detach="bulkDetach"
      @archive="bulkArchive"
      @clear="selection.clear"
    />

    <ItemPanel
      v-if="!panelHost"
      v-model:draft="itemPanelDraft"
      :open="panel.isOpen.value"
      :mode="openMode"
      :statuses="listStatuses"
      :fields="liveFieldList"
      :types="typeChoices"
      :readonly="readonlyList"
      :state="panel.state.value"
      :dirty="panel.dirty.value"
      :error="panel.error.value"
      :crumbs="panelCrumbs"
      :parent="panel.parent.value"
      :children="panel.children.value"
      :notifications="itemNotifications.notifications.value"
      :position="panelPosition"
      :archived="Boolean(itemPanelDraft?.archivedAt)"
      :convert-checklist-entry="addPanelChild"
      @close="panel.closeItem"
      @field="panel.setField"
      @navigate="stepPanel"
      @mode="(mode) => (panel.modeOverride.value = mode)"
      @choose-parent="parentTarget = itemPanelDraft"
      @open-item="panel.openItem"
      @add-child="addPanelChild"
      @retry="panel.save"
      @restore="restorePanelItem"
      @attachments-changed="loadAttachmentCounts"
    />

    <ItemDetailCard
      v-if="selectedItem && !panel.isOpen.value"
      :item="selectedItem"
      :fields="liveFieldList"
      :editable="editable(selectedItem)"
      @change="(field, value) => changeField(selectedItem!, field, value)"
      @invalid="fieldNotice = $event"
    />

    <NameDialog
      :open="Boolean(subitemParent)"
      :title="`Nouveau sous-élément de ${subitemParent ? itemTitle(subitemParent) : ''}`"
      label="Titre du sous-élément"
      confirm-label="Créer"
      :busy="actions.pending.value"
      @close="subitemParent = null"
      @submit="addSubitem"
    />
    <ParentDialog
      :open="Boolean(parentTarget)"
      :item="parentTarget"
      :choices="parentTarget ? parentChoices(listItems, parentTarget) : []"
      :busy="actions.pending.value"
      :stacked="panel.isOpen.value"
      @close="parentTarget = null"
      @submit="changeParent"
    />

    <FieldDialog
      :open="newFieldOpen"
      :busy="newFieldBusy"
      :error="newFieldError"
      @close="newFieldOpen = false"
      @submit="createField"
    />

    <ListFieldsModal
      v-model:fields="fields"
      :open="fieldsOpen"
      :list="list"
      :readonly="readonlyList"
      @close="fieldsOpen = false"
    />

    <ListSettingsModal
      v-model:lists="lists"
      v-model:items="items"
      :open="settingsOpen"
      :list="activeList"
      :readonly="readonlyList"
      :saved-views="savedViews"
      :dashboards="dashboards"
      :reload="reload"
      v-model:fields="fields"
      @close="settingsOpen = false"
      @open-mode="saveListOpenMode"
    />
  </div>
</template>
