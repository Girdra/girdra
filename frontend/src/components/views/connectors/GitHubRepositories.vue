<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'

import InlineAlert from '@/components/ds/InlineAlert.vue'
import SkeletonRow from '@/components/ds/SkeletonRow.vue'
import Button from '@/components/ui/Button.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import Input from '@/components/ui/Input.vue'
import { ToggleGroup, ToggleGroupItem } from '@/components/ui/toggle-group'
import { api } from '@/lib/api'
import {
  HEALTH_DISPLAY,
  matchesSearch,
  repositoryRow,
  sortRows,
  type RepositoryHealth,
} from '@/lib/githubRepositories'
import { describeGitHubSync, waitGitHubSync } from '@/lib/githubSync'
import type { Connector, GitHubListMappings, GitHubSyncRun } from '@/types/api'
import GitHubRepositoryEditor from './GitHubRepositoryEditor.vue'
import GitHubRepositoryRow from './GitHubRepositoryRow.vue'
import { t } from '@/i18n'

/**
 * All the repositories of a connector: their state, their list and what they trigger. Changes are
 * made in a panel, one repository at a time.
 */
const props = defineProps<{ connector: Connector }>()
const emit = defineEmits<{ updated: [] }>()

/** Up to this number, everything fits on the screen: sentences unfolded, no search or filter. */
const SHORT_LIST = 5
type Filter = 'all' | RepositoryHealth

const state = ref<GitHubListMappings | null>(null)
const syncErrors = ref<GitHubSyncRun['errors']>([])
const syncUnknown = ref(false)
const loading = ref(false)
const error = ref('')
const search = ref('')
const filter = ref<Filter>('all')
/** Repositories whose default display was changed by the person. */
const toggled = ref(new Set<string>())
const allExpanded = ref<boolean | null>(null)
const editing = ref('')
const syncing = ref('')
const syncMessage = ref('')
const syncFailure = ref('')

const rows = computed(() => {
  const value = state.value
  if (!value) return []
  return sortRows(
    value.mappings.map((mapping) => repositoryRow(mapping, value.lists, syncErrors.value)),
  )
})
const longList = computed(() => rows.value.length > SHORT_LIST)
const expandedByDefault = computed(() => allExpanded.value ?? !longList.value)
const filters = computed(() => {
  const count = (health: RepositoryHealth) =>
    rows.value.filter((row) => row.health === health).length
  return [
    { value: 'all' as Filter, label: t('common.all'), count: rows.value.length },
    ...(['error', 'quiet', 'unlinked', 'ok'] as const).map((health) => ({
      value: health as Filter,
      label: HEALTH_DISPLAY[health].filter,
      count: count(health),
    })),
  ].filter((entry) => entry.count > 0 || entry.value === filter.value)
})
const visibleRows = computed(() =>
  longList.value
    ? rows.value.filter(
        (row) =>
          (filter.value === 'all' || row.health === filter.value) &&
          matchesSearch(row, search.value),
      )
    : rows.value,
)
const connectorErrors = computed(() => syncErrors.value.filter((entry) => !entry.repository))
const editedMapping = computed(() =>
  state.value?.mappings.find((mapping) => mapping.repository === editing.value),
)

const isExpanded = (repository: string) => toggled.value.has(repository) !== expandedByDefault.value

function toggle(repository: string) {
  const next = new Set(toggled.value)
  if (!next.delete(repository)) next.add(repository)
  toggled.value = next
}

function toggleAll() {
  allExpanded.value = !expandedByDefault.value
  toggled.value = new Set()
}

function setFilter(value: unknown) {
  // A second click on the active filter comes back to all repositories.
  filter.value = (value as Filter | undefined) || 'all'
}

function resetFilters() {
  search.value = ''
  filter.value = 'all'
}

async function load() {
  loading.value = true
  error.value = ''
  const status = api.githubSyncStatus(props.connector.id).then(
    (run) => ({ errors: run.errors ?? [], unknown: false }),
    () => ({ errors: [], unknown: true }),
  )
  try {
    state.value = await api.githubConnectorListMappings(props.connector.id)
    const { errors, unknown } = await status
    syncErrors.value = errors
    syncUnknown.value = unknown
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : t('githubRepositories.loadFailed')
  } finally {
    loading.value = false
  }
}

function saved(value: GitHubListMappings) {
  state.value = value
  editing.value = ''
  emit('updated')
}

async function listCreated() {
  await load()
  emit('updated')
}

async function syncIssues(repository: string) {
  if (syncing.value) return
  syncing.value = repository
  syncMessage.value = ''
  syncFailure.value = ''
  try {
    const run = await waitGitHubSync(
      props.connector.id,
      await api.syncGitHubIssues(props.connector.id, repository),
    )
    const message = `${repository}: ${describeGitHubSync(run)}`
    if (run.errors.length) syncFailure.value = message
    else syncMessage.value = message
    if (run.status !== 'running') {
      // The server only keeps the last sync: the errors of the other repositories remain.
      const others = syncErrors.value.filter(
        (entry) => entry.repository?.toLowerCase() !== repository.toLowerCase(),
      )
      syncErrors.value = [...others, ...run.errors]
    }
  } catch (cause) {
    syncFailure.value = t('common.labelValue', {
      label: repository,
      value: cause instanceof Error ? cause.message : t('githubRepositories.syncImpossible'),
    })
  } finally {
    syncing.value = ''
  }
}

watch(
  () => props.connector.version,
  (version) => {
    if (version !== state.value?.version) void load()
  },
)
onMounted(load)
</script>

<template>
  <section class="grid min-w-0 gap-3" :aria-label="t('githubRepositories.title')">
    <InlineAlert v-if="error" variant="error" :title="t('githubRepositories.unavailable')">
      {{ t('githubRepositories.retryHint', { error }) }}
      <template #action>
        <Button size="sm" variant="outline" :disabled="loading" @click="load">{{
          t('common.retry')
        }}</Button>
      </template>
    </InlineAlert>
    <InlineAlert
      v-if="connectorErrors.length"
      variant="warning"
      :title="t('githubRepositories.syncFailed')"
    >
      {{ connectorErrors[0]!.message }}
    </InlineAlert>
    <InlineAlert
      v-if="syncMessage"
      variant="success"
      :title="t('githubRepositories.issuesSynced')"
      dismissible
      @dismiss="syncMessage = ''"
    >
      {{ syncMessage }}
    </InlineAlert>
    <InlineAlert v-if="syncFailure" variant="error" :title="t('githubRepositories.syncIncomplete')">
      {{ syncFailure }}
    </InlineAlert>

    <SkeletonRow v-if="loading && !state" :count="4" />
    <template v-else-if="state">
      <div v-if="longList" class="grid gap-2">
        <Input
          v-model="search"
          type="search"
          :placeholder="t('githubRepositories.search')"
          :aria-label="t('githubRepositories.search')"
        />
        <div class="flex flex-wrap items-center justify-between gap-2">
          <ToggleGroup
            type="single"
            variant="outline"
            :spacing="1"
            :model-value="filter"
            class="flex-wrap"
            :aria-label="t('githubRepositories.filterByState')"
            @update:model-value="setFilter"
          >
            <ToggleGroupItem
              v-for="entry in filters"
              :key="entry.value"
              :value="entry.value"
              class="gap-1.5 text-xs"
            >
              {{ entry.label }}
              <span class="text-fg-secondary tabular-nums">{{ entry.count }}</span>
            </ToggleGroupItem>
          </ToggleGroup>
          <Button variant="ghost" size="sm" @click="toggleAll">
            {{
              expandedByDefault
                ? t('githubRepositories.hideAutomations')
                : t('githubRepositories.showAutomations')
            }}
          </Button>
        </div>
        <p class="sr-only" role="status">
          {{ t('githubRepositories.shownCount', { count: visibleRows.length }) }}
        </p>
      </div>
      <p v-if="syncUnknown" class="ds-caption text-fg-secondary">
        {{ t('githubRepositories.lastSyncUnknown') }}
      </p>

      <ul
        v-if="visibleRows.length"
        class="divide-y divide-line-subtle overflow-hidden rounded-xl border border-line-subtle bg-surface"
        :aria-label="t('githubRepositories.connected')"
      >
        <GitHubRepositoryRow
          v-for="row in visibleRows"
          :key="row.mapping.repository"
          :row="row"
          :expanded="isExpanded(row.mapping.repository)"
          :syncing="syncing === row.mapping.repository"
          @toggle="toggle(row.mapping.repository)"
          @edit="editing = row.mapping.repository"
          @sync="syncIssues(row.mapping.repository)"
        />
      </ul>
      <EmptyState
        v-else-if="rows.length"
        :title="t('githubRepositories.noMatch')"
        :description="t('githubRepositories.noMatchHint')"
      >
        <Button size="sm" variant="outline" @click="resetFilters">{{
          t('githubRepositories.showAll')
        }}</Button>
      </EmptyState>
    </template>

    <GitHubRepositoryEditor
      v-if="state && editedMapping"
      :key="editing"
      :connector-id="connector.id"
      :version="state.version"
      :mapping="editedMapping"
      :lists="state.lists"
      @close="editing = ''"
      @saved="saved"
      @list-created="listCreated"
      @reload="load"
    />
  </section>
</template>
