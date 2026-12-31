<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import Card from '@/components/ui/Card.vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import SelectField from '@/components/ds/SelectField.vue'
import { api } from '@/lib/api'
import type { ApiErrorBody, Connector, GitHubSyncError, GitHubWebhookEvent } from '@/types/api'
import { serverMessage } from '@/lib/api/messages'
import { t } from '@/i18n'
import { formatDate } from '@/i18n/format'

const connectors = ref<Connector[]>([])
const entries = ref<GitHubJournalEntry[]>([])
const status = ref('')
const loading = ref(true)
const error = ref('')

type GitHubJournalEntry = {
  id: string
  repository: string
  event: string
  status: string
  receivedAt: string
  attempts?: number
  detail?: string
  detailError?: ApiErrorBody
}

const statusOptions = [
  { value: '', label: t('search.allStatuses') },
  { value: 'processed', label: t('githubLog.accepted') },
  { value: 'failed', label: t('common.error') },
]

const filteredEntries = computed(() => {
  const values = entries.value.filter((entry) => !status.value || entry.status === status.value)

  return values.sort((left, right) => right.receivedAt.localeCompare(left.receivedAt))
})
const hasConnectors = computed(() => connectors.value.length > 0)

function statusLabel(value: string) {
  switch (value) {
    case 'processed':
      return t('githubLog.accepted')
    case 'failed':
      return t('common.error')
    case 'processing':
      return t('runs.state.running')
    case 'pending':
      return t('common.pending')
    default:
      return value
  }
}

function receivedAt(value: string) {
  return formatDate(value, {
    dateStyle: 'medium',
    timeStyle: 'short',
  })
}

function webhookEntry(event: GitHubWebhookEvent): GitHubJournalEntry {
  return {
    id: `callback:${event.deliveryId}`,
    repository: event.repository,
    event: event.event,
    status: event.status,
    receivedAt: event.receivedAt,
    attempts: event.attempts,
    detail: event.lastError,
    detailError: event.lastErrorDetail,
  }
}

function syncErrorEntry(event: GitHubSyncError): GitHubJournalEntry {
  return {
    id: `sync:${event.id}`,
    repository: event.repository ?? '',
    event: t('githubLog.synchronization'),
    status: 'failed',
    receivedAt: event.occurredAt,
    detail: event.message,
    detailError: event,
  }
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    connectors.value = (await api.connectors()).filter(
      (connector) => connector.provider === 'github',
    )
    const connectorEntries = await Promise.all(
      connectors.value.map((connector) => api.githubWebhookEvents(connector.id, status.value)),
    )
    const syncErrorPages =
      status.value === 'processed'
        ? []
        : await Promise.all(connectors.value.map((connector) => api.githubSyncErrors(connector.id)))
    entries.value = [
      ...connectorEntries.flat().map(webhookEntry),
      ...syncErrorPages.flat().map(syncErrorEntry),
    ]
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : t('githubLog.loadFailed')
  } finally {
    loading.value = false
  }
}

function setStatus(value: string) {
  if (status.value === value) return
  status.value = value
  void load()
}

onMounted(() => void load())
</script>

<template>
  <div class="grid gap-4">
    <header class="flex flex-wrap items-end justify-between gap-3">
      <div>
        <h2 class="text-lg font-semibold">{{ t('githubLog.title') }}</h2>
        <p class="text-sm text-muted-foreground">
          {{ t('githubLog.hint') }}
        </p>
      </div>
      <div class="grid min-w-48 gap-1.5">
        <span class="ds-caption text-muted-foreground">{{ t('common.status') }}</span>
        <SelectField
          :model-value="status"
          :options="statusOptions"
          :aria-label="t('githubLog.filter')"
          @update:model-value="setStatus"
        />
      </div>
    </header>

    <InlineAlert v-if="error" variant="error" :title="t('common.error')">{{ error }}</InlineAlert>

    <Card v-if="loading" class="p-4 text-sm text-muted-foreground" aria-live="polite">
      {{ t('githubLog.loading') }}
    </Card>
    <Card v-else-if="!hasConnectors" class="p-4 text-sm text-muted-foreground">
      {{ t('githubLog.noConnector') }}
    </Card>
    <Card v-else-if="filteredEntries.length === 0" class="p-4 text-sm text-muted-foreground">
      {{ t('githubLog.empty') }}
    </Card>
    <Card v-else class="overflow-hidden">
      <div class="overflow-x-auto">
        <table class="w-full min-w-[44rem] text-left text-sm">
          <thead class="border-b border-line-subtle bg-subtle text-fg-secondary">
            <tr>
              <th scope="col" class="px-4 py-3 font-medium">{{ t('githubLog.receivedAt') }}</th>
              <th scope="col" class="px-4 py-3 font-medium">{{ t('pullRequests.repository') }}</th>
              <th scope="col" class="px-4 py-3 font-medium">{{ t('githubLog.event') }}</th>
              <th scope="col" class="px-4 py-3 font-medium">{{ t('common.status') }}</th>
              <th scope="col" class="px-4 py-3 font-medium">{{ t('githubLog.attempts') }}</th>
              <th scope="col" class="px-4 py-3 font-medium">{{ t('githubLog.details') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="event in filteredEntries"
              :key="event.id"
              class="border-b border-line-subtle last:border-0"
            >
              <td class="whitespace-nowrap px-4 py-3">{{ receivedAt(event.receivedAt) }}</td>
              <td class="px-4 py-3">{{ event.repository || '—' }}</td>
              <td class="px-4 py-3">{{ event.event }}</td>
              <td class="px-4 py-3">{{ statusLabel(event.status) }}</td>
              <td class="px-4 py-3">{{ event.attempts ?? '—' }}</td>
              <td class="max-w-md px-4 py-3">
                {{ serverMessage(event.detailError, event.detail) || '—' }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </Card>
  </div>
</template>
