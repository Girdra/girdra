<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import Card from '@/components/ui/Card.vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import SelectField from '@/components/ds/SelectField.vue'
import { api } from '@/lib/api'
import type { Connector, GitHubSyncError, GitHubWebhookEvent } from '@/types/api'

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
}

const statusOptions = [
  { value: '', label: 'Tous les statuts' },
  { value: 'processed', label: 'Accepté' },
  { value: 'failed', label: 'Erreur' },
]

const filteredEntries = computed(() => {
  const values = entries.value.filter((entry) => !status.value || entry.status === status.value)

  return values.sort((left, right) => right.receivedAt.localeCompare(left.receivedAt))
})
const hasConnectors = computed(() => connectors.value.length > 0)

function statusLabel(value: string) {
  switch (value) {
    case 'processed':
      return 'Accepté'
    case 'failed':
      return 'Erreur'
    case 'processing':
      return 'En cours'
    case 'pending':
      return 'En attente'
    default:
      return value
  }
}

function receivedAt(value: string) {
  return new Intl.DateTimeFormat('fr-FR', {
    dateStyle: 'medium',
    timeStyle: 'short',
  }).format(new Date(value))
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
  }
}

function syncErrorEntry(event: GitHubSyncError): GitHubJournalEntry {
  return {
    id: `sync:${event.id}`,
    repository: event.repository ?? '',
    event: 'Synchronisation GitHub',
    status: 'failed',
    receivedAt: event.occurredAt,
    detail: event.message,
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
    error.value =
      cause instanceof Error ? cause.message : 'Chargement du journal GitHub impossible.'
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
        <h2 class="text-lg font-semibold">Journal GitHub</h2>
        <p class="text-sm text-muted-foreground">
          Historique des callbacks et des erreurs de synchronisation.
        </p>
      </div>
      <div class="grid min-w-48 gap-1.5">
        <span class="ds-caption text-muted-foreground">Statut</span>
        <SelectField
          :model-value="status"
          :options="statusOptions"
          aria-label="Filtrer le journal par statut"
          @update:model-value="setStatus"
        />
      </div>
    </header>

    <InlineAlert v-if="error" variant="error" title="Erreur">{{ error }}</InlineAlert>

    <Card v-if="loading" class="p-4 text-sm text-muted-foreground" aria-live="polite">
      Chargement du journal…
    </Card>
    <Card v-else-if="!hasConnectors" class="p-4 text-sm text-muted-foreground">
      Aucun connecteur GitHub configuré.
    </Card>
    <Card v-else-if="filteredEntries.length === 0" class="p-4 text-sm text-muted-foreground">
      Aucune entrée pour ce statut.
    </Card>
    <Card v-else class="overflow-hidden">
      <div class="overflow-x-auto">
        <table class="w-full min-w-[44rem] text-left text-sm">
          <thead class="border-b border-line-subtle bg-subtle text-fg-secondary">
            <tr>
              <th scope="col" class="px-4 py-3 font-medium">Reçu le</th>
              <th scope="col" class="px-4 py-3 font-medium">Dépôt</th>
              <th scope="col" class="px-4 py-3 font-medium">Événement</th>
              <th scope="col" class="px-4 py-3 font-medium">Statut</th>
              <th scope="col" class="px-4 py-3 font-medium">Tentatives</th>
              <th scope="col" class="px-4 py-3 font-medium">Détail</th>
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
              <td class="max-w-md px-4 py-3">{{ event.detail || '—' }}</td>
            </tr>
          </tbody>
        </table>
      </div>
    </Card>
  </div>
</template>
