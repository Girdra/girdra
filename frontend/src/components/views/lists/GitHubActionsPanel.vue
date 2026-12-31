<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import GitHubRunStatus from '@/components/views/lists/GitHubRunStatus.vue'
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
    :class="compact ? 'max-w-[42rem] flex-1' : 'max-w-[24rem] shrink'"
  >
    <span class="ds-caption shrink-0 text-muted-foreground">{{ t('common.actions') }}</span>
    <InlineAlert v-if="error" variant="error" :title="t('common.error')">{{ error }}</InlineAlert>
    <div v-else :class="['flex min-w-0 flex-wrap gap-1', compact && 'flex-1']">
      <GitHubRunStatus
        v-for="target in targets"
        :key="`${target.connectorId}:${target.repository}`"
        :connector-id="target.connectorId"
        :repository="target.repository"
        :list-id="listId"
        :compact="compact"
        class="min-w-0"
        :class="compact && 'flex-1 basis-[18rem]'"
      />
    </div>
  </section>
</template>
