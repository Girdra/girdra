<script setup lang="ts">
import { ref } from 'vue'
import { Bell, Smartphone } from '@lucide/vue'
import Button from '@/components/ui/Button.vue'
import type { NotificationSubscription } from '@/types/api'

/** Notifications Web Push de cet appareil : activer, tester, révoquer. */
defineProps<{ subscriptions: NotificationSubscription[] }>()
const emit = defineEmits<{ enable: []; test: []; revoke: [id: string] }>()
const testing = ref(false)
async function test() {
  testing.value = true
  emit('test')
  testing.value = false
}
</script>

<template>
  <div class="w-80 max-w-full space-y-3">
    <div class="flex gap-2">
      <Bell class="mt-0.5 size-4 shrink-0 text-ic-secondary" aria-hidden="true" />
      <div class="min-w-0">
        <h3 class="ds-body-sm-strong">Notifications sur cet appareil</h3>
        <p class="ds-caption text-fg-secondary">
          Recevez les alertes Girdra même lorsque l’application est fermée.
        </p>
      </div>
    </div>
    <div class="flex flex-wrap gap-2">
      <Button size="sm" @click="emit('enable')">Activer</Button>
      <Button variant="outline" size="sm" :disabled="testing" @click="test">Tester</Button>
    </div>
    <ul v-if="subscriptions.length" class="grid gap-1 border-t border-line-subtle pt-2">
      <li
        v-for="subscription in subscriptions"
        :key="subscription.id"
        class="flex min-w-0 items-center justify-between gap-2"
      >
        <span class="ds-caption flex min-w-0 items-center gap-1.5">
          <Smartphone class="size-3.5 shrink-0" aria-hidden="true" />
          <span class="truncate" :title="subscription.userAgent">{{
            subscription.userAgent || 'Appareil enregistré'
          }}</span>
        </span>
        <Button variant="ghost" size="sm" @click="emit('revoke', subscription.id)">Révoquer</Button>
      </li>
    </ul>
  </div>
</template>
