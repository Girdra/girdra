<script setup lang="ts">
import { onMounted, ref } from 'vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import { api } from '@/lib/api'
import { t } from '@/i18n'
import type { PortalVisitorAdmin } from '@/types/api'

/** The people who signed in to the public portal, and the owner's way to block one. */
const visitors = ref<PortalVisitorAdmin[]>([])
const error = ref('')
const busy = ref(false)

async function load() {
  try {
    visitors.value = await api.portalVisitors()
  } catch {
    error.value = t('visitors.loadFailed')
  }
}

async function toggle(visitor: PortalVisitorAdmin) {
  busy.value = true
  error.value = ''
  try {
    const saved = await api.blockPortalVisitor(visitor.id, !visitor.blocked)
    visitors.value = visitors.value.map((value) => (value.id === saved.id ? saved : value))
  } catch {
    error.value = t('visitors.saveFailed')
  } finally {
    busy.value = false
  }
}

const day = (value: string) => value.slice(0, 10)

onMounted(load)
</script>

<template>
  <Card class="grid gap-4 p-4" data-testid="portal-visitors">
    <div>
      <h2 class="text-lg font-semibold">{{ t('visitors.title') }}</h2>
      <p class="text-sm text-muted-foreground">{{ t('visitors.hint') }}</p>
    </div>
    <ul v-if="visitors.length" class="divide-y rounded-lg border">
      <li
        v-for="visitor in visitors"
        :key="visitor.id"
        class="flex items-center justify-between gap-3 p-3 text-sm"
      >
        <span class="flex min-w-0 items-center gap-3">
          <img
            :src="visitor.avatarUrl"
            alt=""
            class="size-8 rounded-full"
            loading="lazy"
            referrerpolicy="no-referrer"
          />
          <span class="grid min-w-0">
            <span class="truncate font-medium">
              {{ visitor.login }}
              <span v-if="visitor.blocked" class="text-destructive">
                · {{ t('visitors.blocked') }}
              </span>
            </span>
            <span class="text-xs text-muted-foreground">
              {{ t('visitors.lastSeen', { date: day(visitor.lastSeenAt) }) }}
            </span>
          </span>
        </span>
        <Button
          type="button"
          size="sm"
          variant="ghost"
          :disabled="busy"
          :aria-label="
            visitor.blocked
              ? t('visitors.unblockNamed', { login: visitor.login })
              : t('visitors.blockNamed', { login: visitor.login })
          "
          @click="toggle(visitor)"
        >
          {{ visitor.blocked ? t('visitors.unblock') : t('visitors.block') }}
        </Button>
      </li>
    </ul>
    <p v-else class="text-sm text-muted-foreground">{{ t('visitors.empty') }}</p>
    <InlineAlert v-if="error" variant="error">{{ error }}</InlineAlert>
  </Card>
</template>
