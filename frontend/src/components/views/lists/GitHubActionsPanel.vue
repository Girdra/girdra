<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import { ChevronDown } from '@/components/icons'
import Popover from '@/components/ui/Popover.vue'
import GitHubRunStatus, { type RunSummary } from '@/components/views/lists/GitHubRunStatus.vue'
import { relativeLabel } from '@/lib/githubRuns'
import { api } from '@/lib/api'
import type { Connector } from '@/types/api'
import { t } from '@/i18n'

const props = withDefaults(defineProps<{ listId: string; compact?: boolean }>(), { compact: false })

const connectors = ref<Connector[]>([])
const loading = ref(true)
const error = ref('')

function mappedRepositories(connector: Connector) {
  try {
    const mappings = JSON.parse(connector.config.repositoryListMappings ?? '{}') as Record<
      string,
      string
    >
    const allowed = new Set(
      (connector.config.repositories ?? '').split(',').map((value) => value.trim().toLowerCase()),
    )
    return Object.entries(mappings)
      .filter(
        ([repository, listId]) => listId === props.listId && allowed.has(repository.toLowerCase()),
      )
      .map(([repository]) => repository)
  } catch {
    return []
  }
}

const targets = computed(() =>
  connectors.value
    .filter(
      (connector) =>
        connector.provider === 'github' && connector.status === 'active' && !connector.archivedAt,
    )
    .flatMap((connector) =>
      mappedRepositories(connector).map((repository) => ({
        connectorId: connector.id,
        repository,
      })),
    ),
)

const key = (target: { connectorId: string; repository: string }) =>
  `${target.connectorId}:${target.repository}`

/** At most this many repositories stay visible; the others are in the menu. */
const VISIBLE = 2
const summaries = ref<Record<string, RunSummary>>({})
const chosen = ref('')
const menuOpen = ref(false)

/** Most recent activity first; what nobody read yet keeps the order of the connector. */
const ordered = computed(() =>
  targets.value
    .map((target, index) => ({ target, index, at: summaries.value[key(target)]?.at ?? 0 }))
    .sort((a, b) => b.at - a.at || a.index - b.index)
    .map((entry) => entry.target),
)
const visibleKeys = computed(() => {
  const keys = ordered.value.slice(0, VISIBLE).map(key)
  const pick = chosen.value
  if (pick && !keys.includes(pick) && ordered.value.some((target) => key(target) === pick))
    keys[keys.length - 1] = pick
  return new Set(keys)
})
const hidden = computed(() => ordered.value.filter((target) => !visibleKeys.value.has(key(target))))

function choose(target: { connectorId: string; repository: string }) {
  chosen.value = key(target)
  menuOpen.value = false
}

const dot = {
  success: 'bg-fg-success',
  danger: 'bg-fg-danger',
  neutral: 'bg-ic-secondary',
} as const

async function load() {
  loading.value = true
  error.value = ''
  try {
    connectors.value = typeof api.connectors === 'function' ? await api.connectors() : []
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : t('runs.loadFailed')
  } finally {
    loading.value = false
  }
}

onMounted(() => void load())
</script>

<template>
  <section
    v-if="error || targets.length"
    aria-label="GitHub Actions"
    class="flex min-w-0 items-center gap-1.5"
    :class="
      compact
        ? 'max-w-[42rem] flex-1 @max-3xl:max-w-none @max-3xl:basis-full'
        : 'max-w-[24rem] shrink'
    "
  >
    <span class="ds-caption shrink-0 text-muted-foreground max-xl:sr-only">{{
      t('common.actions')
    }}</span>
    <InlineAlert v-if="error" variant="error" :title="t('common.error')">{{ error }}</InlineAlert>
    <div v-else :class="['flex min-w-0 flex-wrap gap-1', compact && 'flex-1']">
      <GitHubRunStatus
        v-for="target in ordered"
        v-show="visibleKeys.has(key(target))"
        :key="key(target)"
        :connector-id="target.connectorId"
        :repository="target.repository"
        :list-id="listId"
        :compact="compact"
        class="min-w-0"
        :class="compact && 'flex-1 basis-[18rem]'"
        @summary="summaries[key(target)] = $event"
      />
      <Popover
        v-if="targets.length > VISIBLE"
        v-model:open="menuOpen"
        :label="t('runs.repositories')"
        :trigger-label="t('runs.moreRepositories', { count: hidden.length })"
        align="end"
        panel-class="w-[min(22rem,calc(100vw-1rem))] p-1"
        trigger-class="h-7 self-center rounded-md px-2"
      >
        <template #trigger>
          <span class="tabular-nums">+{{ hidden.length }}</span>
          <ChevronDown class="size-3" aria-hidden="true" />
        </template>
        <ul class="grid gap-0.5">
          <li v-for="target in ordered" :key="key(target)">
            <button
              type="button"
              class="ds-body-sm flex min-h-8 w-full items-center gap-2 rounded-md px-2 text-left hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
              :aria-current="visibleKeys.has(key(target)) ? 'true' : undefined"
              @click="choose(target)"
            >
              <span
                aria-hidden="true"
                class="size-2 shrink-0 rounded-full"
                :class="[
                  dot[summaries[key(target)]?.tone ?? 'neutral'],
                  summaries[key(target)]?.running && 'animate-pulse',
                ]"
              />
              <span class="min-w-0 flex-1 truncate" :title="target.repository">{{
                target.repository
              }}</span>
              <span class="ds-caption shrink-0 text-muted-foreground">{{
                summaries[key(target)]?.at
                  ? relativeLabel(new Date(summaries[key(target)]!.at).toISOString())
                  : ''
              }}</span>
            </button>
          </li>
        </ul>
      </Popover>
    </div>
  </section>
</template>
