<script setup lang="ts">
import { SETTINGS_TABS, type SettingsTab } from '@/composables/useSettingsTab'
import { cn } from '@/lib/utils'
import { t } from '@/i18n'

const tab = defineModel<SettingsTab>({ required: true })
const label = (name: SettingsTab) =>
  ({
    general: t('settings.tabs.general'),
    security: t('settings.tabs.security'),
    notifications: t('settings.tabs.notifications'),
    portal: t('settings.tabs.portal'),
    system: t('settings.tabs.system'),
  })[name]

function move(event: KeyboardEvent, index: number) {
  const step = event.key === 'ArrowRight' ? 1 : event.key === 'ArrowLeft' ? -1 : 0
  if (!step) return
  event.preventDefault()
  const next = (index + step + SETTINGS_TABS.length) % SETTINGS_TABS.length
  tab.value = SETTINGS_TABS[next]!
  document.getElementById(`settings-tab-${SETTINGS_TABS[next]}`)?.focus()
}
</script>

<template>
  <div
    class="mb-5 flex gap-1 overflow-x-auto border-b border-line-subtle"
    role="tablist"
    :aria-label="t('settings.tabs.label')"
  >
    <button
      v-for="(name, index) in SETTINGS_TABS"
      :id="`settings-tab-${name}`"
      :key="name"
      type="button"
      role="tab"
      :aria-selected="tab === name"
      :aria-controls="`settings-panel-${name}`"
      :tabindex="tab === name ? 0 : -1"
      :class="
        cn(
          'ds-body-sm -mb-px shrink-0 border-b-2 px-3 py-2 font-medium focus-visible:shadow-focus focus-visible:outline-none',
          tab === name
            ? 'border-foreground text-foreground'
            : 'border-transparent text-muted-foreground hover:text-foreground',
        )
      "
      @click="tab = name"
      @keydown="move($event, index)"
    >
      {{ label(name) }}
    </button>
  </div>
</template>
