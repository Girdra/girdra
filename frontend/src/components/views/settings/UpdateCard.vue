<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import { api } from '@/lib/api'
import { t } from '@/i18n'
import type { UpdateStatus } from '@/types/api'

/**
 * Current and expected versions, and the request to deploy the new release.
 * Hidden unless the server turned the feature on (UPDATES_ENABLED). The host
 * agent does the deployment; the page follows its progress.
 */
const POLL_MS = 5000
const status = ref<UpdateStatus | null>(null)
const busy = ref(false)
const error = ref('')
let timer: ReturnType<typeof setInterval> | undefined

const inFlight = computed(
  () =>
    status.value?.request?.status === 'requested' || status.value?.request?.status === 'running',
)
const canDeploy = computed(
  () => !!status.value?.updateAvailable && status.value.agentConfigured && !inFlight.value,
)
const agentSeen = computed(() => {
  const seen = status.value?.agentSeenAt
  return seen
    ? t('updates.agentSeen', { time: new Date(seen).toLocaleString() })
    : t('updates.agentNever')
})

const requestText = computed(() => {
  const request = status.value?.request
  if (!request) return ''
  const params = { version: request.version }
  if (request.status === 'requested') return t('updates.status.requested', params)
  if (request.status === 'running') return t('updates.status.running', params)
  if (request.status === 'done') return t('updates.status.done', params)
  return t('updates.status.failed', params)
})

async function refresh() {
  try {
    status.value = await api.updateStatus()
    error.value = ''
  } catch {
    // The API restarts during a deployment: keep the last known state then.
    if (!inFlight.value) error.value = t('updates.loadFailed')
  }
}

function follow() {
  if (timer || !inFlight.value) return
  timer = setInterval(async () => {
    await refresh()
    if (!inFlight.value) stop()
  }, POLL_MS)
}

function stop() {
  if (timer) clearInterval(timer)
  timer = undefined
}

async function deploy() {
  if (busy.value || !status.value) return
  if (!window.confirm(t('updates.confirm', { version: status.value.latest }))) return
  busy.value = true
  error.value = ''
  try {
    status.value = await api.requestUpdate()
    follow()
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : t('updates.loadFailed')
  } finally {
    busy.value = false
  }
}

onMounted(async () => {
  await refresh()
  follow()
})
onBeforeUnmount(stop)
</script>

<template>
  <Card v-if="status?.enabled" class="grid min-w-0 gap-4 p-4 sm:p-6" data-testid="update-card">
    <h2 class="font-semibold">{{ t('updates.title') }}</h2>
    <dl class="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
      <dt class="text-muted-foreground">{{ t('updates.current') }}</dt>
      <dd data-testid="update-current">{{ status.current }}</dd>
      <dt class="text-muted-foreground">{{ t('updates.expected') }}</dt>
      <dd data-testid="update-expected">{{ status.latest || '—' }}</dd>
    </dl>
    <p v-if="status.checkFailed" class="text-sm text-fg-warning">{{ t('updates.checkFailed') }}</p>
    <p v-else-if="status.updateAvailable" class="text-sm">
      {{ t('updates.available') }}
      <a
        v-if="status.releaseUrl"
        :href="status.releaseUrl"
        class="underline"
        target="_blank"
        rel="noopener noreferrer"
        >{{ t('updates.releaseNotes') }}</a
      >
    </p>
    <p v-else class="text-sm text-muted-foreground">{{ t('updates.upToDate') }}</p>
    <InlineAlert
      v-if="status.request"
      :variant="
        status.request.status === 'failed'
          ? 'error'
          : status.request.status === 'done'
            ? 'success'
            : 'info'
      "
      data-testid="update-request"
    >
      {{ requestText }}
      <span v-if="status.request.message"> — {{ status.request.message }}</span>
    </InlineAlert>
    <p v-if="!status.agentConfigured" class="text-sm text-fg-warning">{{ t('updates.noAgent') }}</p>
    <p v-else class="text-xs text-muted-foreground">{{ agentSeen }}</p>
    <Button
      v-if="status.updateAvailable"
      type="button"
      class="w-full sm:w-auto sm:justify-self-start"
      :disabled="busy || !canDeploy"
      @click="deploy"
    >
      {{ busy ? t('updates.deploying') : t('updates.deploy', { version: status.latest }) }}
    </Button>
    <InlineAlert v-if="error" variant="error">{{ error }}</InlineAlert>
  </Card>
</template>
