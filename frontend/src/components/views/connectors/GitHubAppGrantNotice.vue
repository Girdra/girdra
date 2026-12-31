<script setup lang="ts">
import { externalUrl } from '@/lib/externalUrl'
import { computed, onMounted, ref } from 'vue'
import { ExternalLink, RefreshCw } from '@lucide/vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import Button from '@/components/ui/Button.vue'
import { api } from '@/lib/api'
import type { GitHubAppGrant, GitHubPermissionGap } from '@/types/api'

/**
 * Compare l'App GitHub du connecteur au manifeste Girdra. GitHub ne permet pas de modifier par API
 * les permissions ou les événements d'une App déjà créée : on indique précisément quoi ajouter
 * sur l'App, puis quoi accepter sur l'installation, avec les liens directs.
 */
const props = defineProps<{ connectorId: string }>()

const EVENT_LABELS: Record<string, string> = {
  issues: 'Issues',
  pull_request: 'Pull request',
  pull_request_review: 'Pull request review',
  push: 'Push',
  workflow_run: 'Workflow run',
  workflow_job: 'Workflow job',
  check_run: 'Check run',
}
const PERMISSION_LABELS: Record<string, string> = {
  metadata: 'Metadata',
  actions: 'Actions',
  checks: 'Checks',
  contents: 'Contents',
  issues: 'Issues',
  pull_requests: 'Pull requests',
}
const LEVEL_LABELS: Record<string, string> = { read: 'lecture seule', write: 'lecture et écriture' }

const grant = ref<GitHubAppGrant | null>(null)
const error = ref('')
const loading = ref(false)

const appToChange = computed(
  () => (grant.value?.appPermissions.length ?? 0) + (grant.value?.appEvents.length ?? 0) > 0,
)
const installationToAccept = computed(
  () =>
    (grant.value?.installationPermissions.length ?? 0) +
      (grant.value?.installationEvents.length ?? 0) >
    0,
)

function permissionLabel(value: GitHubPermissionGap) {
  return `${PERMISSION_LABELS[value.name] ?? value.name} : ${LEVEL_LABELS[value.required] ?? value.required}`
}

function eventLabel(value: string) {
  return EVENT_LABELS[value] ?? value
}

async function load() {
  loading.value = true
  try {
    grant.value = await api.githubAppGrant(props.connectorId)
    error.value = ''
  } catch (cause) {
    error.value =
      cause instanceof Error ? cause.message : 'Vérification de l’App GitHub impossible.'
  } finally {
    loading.value = false
  }
}

onMounted(() => void load())
</script>

<template>
  <InlineAlert v-if="error" variant="error" title="App GitHub">{{ error }}</InlineAlert>
  <div
    v-else-if="grant && grant.checkable && !grant.upToDate"
    class="grid gap-2 rounded-md border border-line-subtle p-3 text-sm"
    role="status"
    aria-label="Mise à jour de l’App GitHub"
  >
    <p class="font-medium">
      L’App GitHub n’est pas à jour du manifeste Girdra v{{ grant.manifestVersion }}
    </p>
    <div v-if="appToChange" class="grid gap-1">
      <p>1. Sur l’App, ajoutez puis enregistrez (« Save changes ») :</p>
      <ul class="ml-5 list-disc text-muted-foreground">
        <li v-for="permission in grant.appPermissions" :key="permission.name">
          Permission {{ permissionLabel(permission) }}
        </li>
        <li v-if="grant.appEvents.length">
          Événements : {{ grant.appEvents.map(eventLabel).join(', ') }}
        </li>
      </ul>
      <a
        v-if="grant.appSettingsUrl"
        :href="externalUrl(grant.appSettingsUrl)"
        target="_blank"
        rel="noopener noreferrer"
        class="inline-flex items-center gap-1 underline"
      >
        Ouvrir Permissions &amp; events <ExternalLink class="size-3" aria-hidden="true" />
      </a>
    </div>
    <div v-if="installationToAccept || appToChange" class="grid gap-1">
      <p>
        {{ appToChange ? '2.' : '1.' }} Sur l’installation, acceptez la demande de mise à jour des
        permissions (« Review request »)<template v-if="installationToAccept">
          :
          {{
            [
              ...grant.installationPermissions.map(permissionLabel),
              ...grant.installationEvents.map(eventLabel),
            ].join(', ')
          }}</template
        >.
      </p>
      <a
        v-if="grant.installationSettingsUrl"
        :href="externalUrl(grant.installationSettingsUrl)"
        target="_blank"
        rel="noopener noreferrer"
        class="inline-flex items-center gap-1 underline"
      >
        Ouvrir l’installation <ExternalLink class="size-3" aria-hidden="true" />
      </a>
    </div>
    <Button
      variant="outline"
      size="sm"
      class="justify-self-start"
      :disabled="loading"
      @click="load"
    >
      <RefreshCw class="size-3.5" aria-hidden="true" /> Vérifier à nouveau
    </Button>
  </div>
  <p v-else-if="grant && grant.checkable" class="text-xs text-muted-foreground">
    App GitHub à jour du manifeste Girdra v{{ grant.manifestVersion }}.
  </p>
  <p v-else-if="grant?.reason" class="text-xs text-muted-foreground">{{ grant.reason }}</p>
</template>
