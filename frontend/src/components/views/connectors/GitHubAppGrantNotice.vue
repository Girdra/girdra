<script setup lang="ts">
import { externalUrl } from '@/lib/externalUrl'
import { computed, onMounted, ref } from 'vue'
import { ExternalLink, RefreshCw } from '@/components/icons'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import Button from '@/components/ui/Button.vue'
import { api } from '@/lib/api'
import type { GitHubAppGrant, GitHubPermissionGap } from '@/types/api'
import { serverMessage } from '@/lib/api/messages'
import { t } from '@/i18n'

/**
 * Compares the GitHub App of the connector with the Girdra manifest. GitHub does not allow the
 * permissions or the events of an existing App to be changed through its API: this tells exactly
 * what to add to the App, then what to accept on the installation, with direct links.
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
  actions: t('common.actions'),
  checks: 'Checks',
  contents: 'Contents',
  issues: 'Issues',
  pull_requests: 'Pull requests',
}
const LEVEL_LABELS: Record<string, string> = {
  read: t('githubApp.permission.read'),
  write: t('githubApp.permission.write'),
}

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
  return t('common.labelValue', {
    label: PERMISSION_LABELS[value.name] ?? value.name,
    value: LEVEL_LABELS[value.required] ?? value.required,
  })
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
    error.value = cause instanceof Error ? cause.message : t('githubApp.checkFailed')
  } finally {
    loading.value = false
  }
}

onMounted(() => void load())
</script>

<template>
  <InlineAlert v-if="error" variant="error" :title="t('githubApp.title')">{{ error }}</InlineAlert>
  <div
    v-else-if="grant && grant.checkable && !grant.upToDate"
    class="grid gap-2 rounded-md border border-line-subtle p-3 text-sm"
    role="status"
    :aria-label="t('githubApp.updateTitle')"
  >
    <p class="font-medium">
      {{ t('githubApp.outdated', { version: grant.manifestVersion }) }}
    </p>
    <div v-if="appToChange" class="grid gap-1">
      <p>{{ t('githubApp.stepSettings') }}</p>
      <ul class="ml-5 list-disc text-muted-foreground">
        <li v-for="permission in grant.appPermissions" :key="permission.name">
          {{ t('githubApp.permissionNamed', { name: permissionLabel(permission) }) }}
        </li>
        <li v-if="grant.appEvents.length">
          {{ t('githubApp.events', { events: grant.appEvents.map(eventLabel).join(', ') }) }}
        </li>
      </ul>
      <a
        v-if="grant.appSettingsUrl"
        :href="externalUrl(grant.appSettingsUrl)"
        target="_blank"
        rel="noopener noreferrer"
        class="inline-flex items-center gap-1 underline"
      >
        {{ t('githubApp.openPermissions') }} <ExternalLink class="size-3" aria-hidden="true" />
      </a>
    </div>
    <div v-if="installationToAccept || appToChange" class="grid gap-1">
      <p>
        {{
          installationToAccept
            ? t('githubApp.stepInstallationWith', {
                step: appToChange ? '2.' : '1.',
                names: [
                  ...grant.installationPermissions.map(permissionLabel),
                  ...grant.installationEvents.map(eventLabel),
                ].join(', '),
              })
            : t('githubApp.stepInstallation', { step: '2.' })
        }}
      </p>
      <a
        v-if="grant.installationSettingsUrl"
        :href="externalUrl(grant.installationSettingsUrl)"
        target="_blank"
        rel="noopener noreferrer"
        class="inline-flex items-center gap-1 underline"
      >
        {{ t('githubApp.openInstallation') }} <ExternalLink class="size-3" aria-hidden="true" />
      </a>
    </div>
    <Button
      variant="outline"
      size="sm"
      class="justify-self-start"
      :disabled="loading"
      @click="load"
    >
      <RefreshCw class="size-3.5" aria-hidden="true" /> {{ t('githubApp.checkAgain') }}
    </Button>
  </div>
  <p v-else-if="grant && grant.checkable" class="text-xs text-muted-foreground">
    {{ t('githubApp.upToDate', { version: grant.manifestVersion }) }}
  </p>
  <p v-else-if="grant?.reason" class="text-xs text-muted-foreground">
    {{ serverMessage(grant.reasonDetail, grant.reason) }}
  </p>
</template>
