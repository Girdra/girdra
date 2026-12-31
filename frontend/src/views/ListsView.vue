<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import SkeletonRow from '@/components/ds/SkeletonRow.vue'
import Button from '@/components/ui/Button.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import MotionSwitch from '@/components/ui/MotionSwitch.vue'
import ListScreen from '@/components/views/lists/ListScreen.vue'
import { useListLocation } from '@/composables/useListLocation'
import { useListViews } from '@/composables/useListViews'
import { useAuth } from '@/composables/useAuth'
import { useSyncReplica } from '@/composables/useSyncReplica'
import { WORKSPACE_CHANGED } from '@/composables/useWorkspace'
import {
  api,
  ApiError,
  type OrganizationField,
  type OrganizationItem,
  type OrganizationList,
} from '@/lib/api'
import { normalizeItem, safeText } from '@/lib/itemData'
import { markSummaryItems } from '@/lib/itemCollection'
import { viewIdFromParam } from '@/lib/locations'
import { activeWorkspaceId } from '@/lib/workspaceScope'
import { isSyncReplicaEnabled } from '@/lib/sync/feature'
import { reconcileReplicaItems } from '@/lib/sync/reconcile-items'
import { t } from '@/i18n'

/**
 * Lists workspace: loads the lists, their items and their fields, chooses the displayed list from
 * the address and hands the screen of a list to `ListScreen`.
 */
const route = useRoute()
const router = useRouter()
const lists = ref<OrganizationList[]>([])
const items = ref<Record<string, OrganizationItem[]>>({})
const fields = ref<OrganizationField[]>([])
const dashboards = ref<Awaited<ReturnType<typeof api.listProductivityDashboards>>>([])
const selectedListId = ref('')
const loading = ref(true)
const error = ref('')
const selectedListError = ref('')
const selectedListLoading = ref(false)
const conflict = ref(false)
let itemRequest = 0
let fieldRequest = 0
const location = useListLocation()
const { user, isAdmin } = useAuth()
/** List of the address: readable segments (`/spaces/…`) or historical `?listId=`. */
const requestedListId = computed(() => location.currentListId.value)
const requestedViewId = computed(() =>
  viewIdFromParam(String(route.query.view ?? ''), selectedListId.value),
)
const activeList = computed(() => lists.value.find((list) => list.id === selectedListId.value))
const viewsOnly = computed(() => activeList.value?.access === 'views')
const views = useListViews(selectedListId, requestedViewId, viewsOnly)
const syncEnabled = isSyncReplicaEnabled()
const syncReplica = useSyncReplica(
  () => user.value?.email ?? '',
  () => activeList.value?.spaceId || activeWorkspaceId.value,
)
const syncState = syncReplica.state
const syncError = syncReplica.error
const syncItemsAuthoritative = computed(
  () =>
    syncEnabled &&
    syncReplica.snapshotReady.value &&
    syncState.value !== 'offline' &&
    syncState.value !== 'degraded',
)
watch(
  () => {
    const workspaceId = activeList.value?.spaceId
    return {
      workspaceId,
      listIds: new Set(
        lists.value
          .filter((list) => (list.spaceId || activeWorkspaceId.value) === workspaceId)
          .map((list) => list.id),
      ),
      replicaItems: syncReplica.itemsByList.value,
    }
  },
  ({ workspaceId, listIds, replicaItems }) => {
    if (!syncEnabled || !workspaceId || !syncReplica.hydrated.value) return
    items.value = reconcileReplicaItems(
      items.value,
      listIds,
      replicaItems,
      syncReplica.snapshotReady.value,
    )
  },
  { immediate: true, flush: 'sync' },
)
function normalizeLists(values: OrganizationList[]) {
  return (values ?? [])
    .filter((list): list is OrganizationList => Boolean(list && typeof list.id === 'string'))
    .map((list) => ({
      ...list,
      name: safeText(list.name) || t('lists.untitled'),
      description: safeText(list.description),
      commands: Array.isArray(list.commands) ? list.commands : [],
      sharedWith: Array.isArray(list.sharedWith) ? list.sharedWith : [],
      statuses: Array.isArray(list.statuses) ? list.statuses : [],
      statusSets: Array.isArray(list.statusSets)
        ? list.statusSets.filter(Boolean).map((set) => ({
            ...set,
            statuses: Array.isArray(set.statuses) ? set.statuses : [],
          }))
        : [],
    }))
}

async function loadItems(list: OrganizationList): Promise<OrganizationItem[]> {
  // Without a description: it is read when the card opens.
  const loaded = (await api.listOrganizationItems(list.id, false, { summary: true })) ?? []
  return markSummaryItems(loaded.filter(Boolean).map(normalizeItem), items.value[list.id])
}

async function load(silent = false, onlySelectedList = false) {
  if (onlySelectedList && selectedListId.value) {
    const selected = lists.value.find((list) => list.id === selectedListId.value)
    if (!selected) return
    const request = ++itemRequest
    const itemsAtRequestStart = new Map(
      (items.value[selected.id] ?? []).map((item) => [item.id, item.version]),
    )
    selectedListLoading.value = true
    selectedListError.value = ''
    try {
      const current = await loadItems(selected)
      if (request === itemRequest && selectedListId.value === selected.id) {
        const existing = new Map((items.value[selected.id] ?? []).map((item) => [item.id, item]))
        const incomingIds = new Set(current.map((item) => item.id))
        const reconciled = current.map((item) => {
          const latest = existing.get(item.id)
          // A local move waiting for confirmation is not overwritten by a read that started before
          // it, even at the same version.
          return latest &&
            (latest.version > item.version ||
              (latest.localWritePending === true && latest.version === item.version))
            ? latest
            : item
        })
        for (const item of existing.values()) {
          const versionAtStart = itemsAtRequestStart.get(item.id)
          if (
            !incomingIds.has(item.id) &&
            (versionAtStart === undefined || item.version > versionAtStart)
          )
            reconciled.push(item)
        }
        items.value = { ...items.value, [selected.id]: reconciled }
      }
    } catch (cause) {
      if (request === itemRequest && selectedListId.value === selected.id) {
        selectedListError.value = t('lists.itemsLoadFailed')
        conflict.value = cause instanceof ApiError && cause.status === 409
      }
    } finally {
      if (request === itemRequest) selectedListLoading.value = false
    }
    return
  }
  if (!silent) loading.value = true
  error.value = ''
  selectedListError.value = ''
  conflict.value = false
  try {
    const previousSelection = selectedListId.value
    const [loadedLists, loadedDashboards] = await Promise.all([
      api.listOrganizationLists(),
      // Dashboards stay reserved for administrators.
      isAdmin.value ? api.listProductivityDashboards() : Promise.resolve([]),
      // The tree resolves the readable segments of the address (`/spaces/…`).
      location.loaded.value ? undefined : location.load().catch(() => undefined),
    ])
    lists.value = normalizeLists(loadedLists ?? [])
    dashboards.value = (loadedDashboards ?? []).filter(Boolean)
    const requestedList = requestedListId.value
    if (requestedList && lists.value.some((list) => list.id === requestedList))
      selectedListId.value = requestedList
    else if (!lists.value.some((list) => list.id === selectedListId.value))
      selectedListId.value = lists.value[0]?.id ?? ''
    if (selectedListId.value && selectedListId.value === previousSelection) await load(true, true)
    await views.load()
  } catch (cause) {
    conflict.value = cause instanceof ApiError && cause.status === 409
    error.value = conflict.value ? t('lists.changed') : t('lists.loadFailed')
  } finally {
    loading.value = false
  }
}
const reload = (silent = false) => (silent ? load(true, true) : load())
const reloadSilently = () => {
  void (async () => {
    try {
      lists.value = normalizeLists((await api.listOrganizationLists()) ?? [])
      const requestedList = requestedListId.value
      if (requestedList && lists.value.some((list) => list.id === requestedList))
        selectedListId.value = requestedList
      else if (!lists.value.some((list) => list.id === selectedListId.value))
        selectedListId.value = lists.value[0]?.id ?? ''
      if (selectedListId.value)
        fields.value = await api.listOrganizationFields(selectedListId.value)
    } catch {
      // Keep the current screen visible; a later workspace event or explicit load can retry.
    }
  })()
}

onMounted(() => {
  void load()
  window.addEventListener(WORKSPACE_CHANGED, reloadSilently)
  window.addEventListener('girdra-offline-conflict-discarded', reloadAfterOfflineConflict)
  window.addEventListener('girdra-offline-vault-recovered', reloadAfterOfflineConflict)
})
onBeforeUnmount(() => {
  window.removeEventListener(WORKSPACE_CHANGED, reloadSilently)
  window.removeEventListener('girdra-offline-conflict-discarded', reloadAfterOfflineConflict)
  window.removeEventListener('girdra-offline-vault-recovered', reloadAfterOfflineConflict)
})
function reloadAfterOfflineConflict() {
  void load(true, true)
}
watch(requestedListId, (value) => {
  if (value && lists.value.some((list) => list.id === value)) selectedListId.value = value
})
/**
 * Keeps the readable address of the displayed list: after an address is renamed or a list is moved,
 * the old address no longer names the list and is replaced; an address with ids becomes the one
 * with slugs. An address that names another list is a navigation in progress.
 */
watch(
  () => {
    const listId = selectedListId.value
    if (!listId || !location.loaded.value) return ''
    if (requestedListId.value && requestedListId.value !== listId) return ''
    const target = location.locate(listId, route.query)
    return typeof target === 'object' && 'name' in target ? router.resolve(target).fullPath : ''
  },
  (canonical) => {
    if (canonical && canonical !== route.fullPath) void router.replace(canonical)
  },
)
watch(selectedListId, async (listId) => {
  const request = ++fieldRequest
  if (!listId) {
    fields.value = []
    return
  }
  void load(true, true)
  try {
    const loadedFields = await api.listOrganizationFields(listId)
    if (request === fieldRequest && selectedListId.value === listId) fields.value = loadedFields
  } catch {
    if (request === fieldRequest && selectedListId.value === listId) fields.value = []
  }
})
</script>

<template>
  <div class="space-y-6" :data-sync-state="syncEnabled ? syncState : undefined">
    <InlineAlert
      v-if="syncEnabled && (syncState === 'offline' || syncState === 'degraded')"
      variant="warning"
      :title="t('lists.syncUnavailable')"
    >
      <p v-if="syncState === 'offline'">
        {{ t('lists.cachedHint') }}
      </p>
      <p v-else>
        {{ syncError || t('lists.staleHint') }}
      </p>
    </InlineAlert>
    <SkeletonRow v-if="loading" :count="6" />
    <InlineAlert
      v-else-if="error"
      :variant="conflict ? 'conflict' : 'error'"
      :title="conflict ? t('lists.versionConflict') : t('common.loadFailed')"
    >
      <p>{{ error }}</p>
      <p v-if="conflict" class="text-fg-secondary">{{ t('lists.reloadHint') }}</p>
      <template #action>
        <Button size="sm" variant="outline" @click="load()">
          {{ conflict ? t('lists.reload') : t('common.retry') }}
        </Button>
      </template>
    </InlineAlert>
    <template v-else-if="lists.length">
      <InlineAlert v-if="selectedListError" variant="error" :title="t('common.loadFailed')">
        <p>{{ selectedListError }}</p>
        <template #action>
          <Button size="sm" variant="outline" @click="load(true, true)">{{
            t('common.retry')
          }}</Button>
        </template>
      </InlineAlert>
      <SkeletonRow v-if="selectedListLoading && !items[selectedListId]" :count="6" />
      <MotionSwitch>
        <ListScreen
          v-if="activeList && (!selectedListLoading || items[selectedListId])"
          :key="activeList.id"
          v-model:lists="lists"
          v-model:items="items"
          v-model:fields="fields"
          :list="activeList"
          :dashboards="dashboards"
          :views="views"
          :reload="reload"
          :sync-items-authoritative="syncItemsAuthoritative"
          @select-list="selectedListId = $event"
        />
      </MotionSwitch>
    </template>
    <EmptyState
      v-else
      kind="first-use"
      :title="t('lists.empty')"
      :description="t('lists.emptyHint')"
    />
  </div>
</template>
