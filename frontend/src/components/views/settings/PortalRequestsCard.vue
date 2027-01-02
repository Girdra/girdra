<script setup lang="ts">
import { onMounted, ref } from 'vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import { api } from '@/lib/api'
import { t } from '@/i18n'
import type { PortalRequestQueueItem } from '@/types/api'

/** The requests of visitors that wait for the owner: accept, reject with a reason, or merge. */
type Action = 'reject' | 'merge'

const queue = ref<PortalRequestQueueItem[]>([])
const error = ref('')
const busy = ref(false)
const acting = ref<{ id: string; action: Action } | null>(null)
const text = ref('')

async function load() {
  try {
    queue.value = await api.portalRequestQueue()
  } catch {
    error.value = t('moderation.loadFailed')
  }
}

async function decide(request: PortalRequestQueueItem, run: () => Promise<unknown>) {
  busy.value = true
  error.value = ''
  try {
    await run()
    queue.value = queue.value.filter((value) => value.id !== request.id)
    acting.value = null
    text.value = ''
  } catch {
    error.value = t('moderation.failed')
  } finally {
    busy.value = false
  }
}

const accept = (request: PortalRequestQueueItem) =>
  decide(request, () => api.acceptPortalRequest(request.id))

function ask(request: PortalRequestQueueItem, action: Action) {
  acting.value = { id: request.id, action }
  text.value = ''
}

function confirm(request: PortalRequestQueueItem) {
  const value = text.value.trim()
  if (!value || !acting.value) return
  return acting.value.action === 'reject'
    ? decide(request, () => api.rejectPortalRequest(request.id, value))
    : decide(request, () => api.mergePortalRequest(request.id, value))
}

onMounted(load)
</script>

<template>
  <Card class="grid gap-4 p-4" data-testid="portal-requests">
    <div>
      <h2 class="text-lg font-semibold">{{ t('moderation.title') }}</h2>
      <p class="text-sm text-muted-foreground">{{ t('moderation.hint') }}</p>
    </div>
    <ul v-if="queue.length" class="divide-y rounded-lg border">
      <li v-for="request in queue" :key="request.id" class="grid gap-2 p-3 text-sm">
        <div>
          <p class="font-medium">{{ request.title }}</p>
          <p class="text-xs text-muted-foreground">
            {{ t('moderation.by', { login: request.visitorLogin, list: request.listName }) }}
          </p>
          <p v-if="request.contact" class="text-xs text-muted-foreground">
            {{ t('moderation.contact', { contact: request.contact }) }}
          </p>
        </div>
        <p v-if="request.description" class="whitespace-pre-wrap text-muted-foreground">
          {{ request.description }}
        </p>
        <div v-if="acting?.id === request.id" class="grid gap-2">
          <label class="grid gap-1 text-xs">
            {{ acting.action === 'reject' ? t('moderation.reason') : t('moderation.target') }}
            <input v-model="text" class="input" data-testid="moderation-text" />
          </label>
          <div class="flex gap-2">
            <Button
              type="button"
              size="sm"
              :disabled="busy || !text.trim()"
              data-testid="moderation-confirm"
              @click="confirm(request)"
            >
              {{ t('moderation.confirm') }}
            </Button>
            <Button type="button" size="sm" variant="ghost" @click="acting = null">
              {{ t('moderation.cancel') }}
            </Button>
          </div>
        </div>
        <div v-else class="flex flex-wrap gap-2">
          <Button
            type="button"
            size="sm"
            :disabled="busy"
            :aria-label="`${t('moderation.accept')} — ${request.title}`"
            @click="accept(request)"
          >
            {{ t('moderation.accept') }}
          </Button>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            :disabled="busy"
            :aria-label="`${t('moderation.reject')} — ${request.title}`"
            @click="ask(request, 'reject')"
          >
            {{ t('moderation.reject') }}
          </Button>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            :disabled="busy"
            :aria-label="`${t('moderation.merge')} — ${request.title}`"
            @click="ask(request, 'merge')"
          >
            {{ t('moderation.merge') }}
          </Button>
        </div>
      </li>
    </ul>
    <p v-else class="text-sm text-muted-foreground">{{ t('moderation.empty') }}</p>
    <InlineAlert v-if="error" variant="error">{{ error }}</InlineAlert>
  </Card>
</template>
