<script setup lang="ts">
import { LayoutGrid, Pin, PinOff } from '@/components/icons'
import Popover from '@/components/ui/Popover.vue'
import { useAppPins } from '@/composables/useAppPins'
import { APPS } from '@/lib/apps'
import { t } from '@/i18n'

/**
 * “Apps” menu of the rail: opens an app or pins it to the rail. All apps stay listed at the `/apps`
 * address (same content, reachable without the rail).
 */
defineProps<{ triggerClass: string }>()
const emit = defineEmits<{ navigate: [] }>()
const pins = useAppPins()
</script>

<template>
  <Popover :label="t('nav.apps.title')" :trigger-class="triggerClass" panel-class="w-72 p-1.5">
    <template #trigger>
      <LayoutGrid class="size-4" aria-hidden="true" />
    </template>
    <template #default="{ close }">
      <p class="ds-caption px-2 pt-1 pb-1.5 font-medium text-fg-tertiary">
        {{ t('nav.apps.title') }}
      </p>
      <ul class="grid gap-px" :aria-label="t('appsMenu.title')">
        <li v-for="app in APPS" :key="app.id" class="flex items-center gap-1">
          <RouterLink
            :to="app.to"
            class="flex min-w-0 flex-1 items-center gap-2 rounded-md px-2 py-1.5 hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
            @click="(close(), emit('navigate'))"
          >
            <component
              :is="app.icon"
              class="size-4 shrink-0 text-ic-secondary"
              aria-hidden="true"
            />
            <span class="min-w-0 flex-1">
              <span class="ds-body-sm-strong block truncate">{{ app.name }}</span>
              <span class="ds-caption block truncate text-fg-tertiary">{{ app.description }}</span>
            </span>
          </RouterLink>
          <button
            type="button"
            class="grid size-8 shrink-0 place-items-center rounded-md text-ic-secondary hover:bg-hover hover:text-foreground focus-visible:shadow-focus focus-visible:outline-none disabled:opacity-50"
            :aria-label="
              pins.isPinned(app.id)
                ? t('appsMenu.unpinNamed', { name: app.name })
                : t('appsMenu.pinNamed', { name: app.name })
            "
            :aria-pressed="pins.isPinned(app.id)"
            :title="pins.isPinned(app.id) ? t('common.unpin') : t('common.pin')"
            :disabled="pins.saving.value"
            @click="pins.toggle(app.id)"
          >
            <PinOff v-if="pins.isPinned(app.id)" class="size-4" aria-hidden="true" />
            <Pin v-else class="size-4" aria-hidden="true" />
          </button>
        </li>
      </ul>
      <p v-if="pins.error.value" role="alert" class="ds-caption px-2 pt-1 text-fg-danger">
        {{ pins.error.value }}
      </p>
      <div class="my-1 h-px bg-line-subtle" aria-hidden="true" />
      <RouterLink
        to="/apps"
        class="ds-body-sm flex items-center rounded-md px-2 py-1.5 text-fg-secondary hover:bg-hover hover:text-foreground focus-visible:shadow-focus focus-visible:outline-none"
        @click="(close(), emit('navigate'))"
      >
        {{ t('appsMenu.all') }}
      </RouterLink>
    </template>
  </Popover>
</template>
