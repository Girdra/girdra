<script setup lang="ts">
import { computed, ref } from 'vue'
import {
  AlertCircle,
  Check,
  ChevronDown,
  CloudCheck,
  LoaderCircle,
  Undo2,
} from '@/components/icons'
import Button from '@/components/ui/Button.vue'
import Popover from '@/components/ui/Popover.vue'
import { Switch } from '@/components/ui/switch'
import type { AutosaveStatus } from '@/composables/useListViews'
import { t } from '@/i18n'

/**
 * Saving the view, at the end of the control bar. Without autosave: “View changed” and “Save”
 * appear as soon as a setting changes. With it: a discreet state (“Saving…”, “Saved”) replaces the
 * button. The “Options” menu stays available to turn on autosave, save under another name or
 * discard the changes.
 */
const props = defineProps<{
  dirty: boolean
  canSave: boolean
  isProtected: boolean
  autosave: boolean
  autosaveStatus?: AutosaveStatus
  busy?: boolean
}>()
const emit = defineEmits<{
  save: []
  'save-as-new': []
  revert: []
  autosave: [enabled: boolean]
}>()

const menu = ref(false)
function fromMenu(action: 'save-as-new' | 'revert') {
  menu.value = false
  if (action === 'save-as-new') emit('save-as-new')
  else emit('revert')
}
const status = computed(() => {
  switch (props.autosaveStatus) {
    case 'pending':
    case 'saving':
      return { label: t('common.saving'), icon: LoaderCircle, spin: true }
    case 'error':
      return { label: t('viewSave.unsaved'), icon: AlertCircle, spin: false }
    case 'saved':
      return { label: t('viewSave.saved'), icon: CloudCheck, spin: false }
    default:
      return props.dirty
        ? { label: t('common.saving'), icon: LoaderCircle, spin: true }
        : { label: t('viewSave.autosave'), icon: CloudCheck, spin: false }
  }
})
const ghost = 'h-7 border-transparent bg-transparent px-2 text-fg-secondary hover:text-foreground'
</script>

<template>
  <div class="flex items-center gap-1" role="group" :aria-label="t('viewSave.label')">
    <p
      v-if="autosave"
      class="ds-caption flex items-center gap-1 px-1 text-fg-secondary"
      role="status"
      :title="
        autosaveStatus === 'error' ? t('viewSave.autosaveFailed') : t('viewSave.autosaveHint')
      "
    >
      <component
        :is="status.icon"
        :class="['size-3.5', status.spin && 'animate-spin motion-reduce:animate-none']"
        aria-hidden="true"
      />
      <span class="max-sm:sr-only">{{ status.label }}</span>
    </p>
    <template v-else-if="dirty">
      <p
        class="ds-caption flex items-center gap-1.5 px-1 text-fg-secondary"
        role="status"
        :title="t('viewSave.unsavedChanges')"
      >
        <span aria-hidden="true" class="size-1.5 rounded-full bg-fg-warning" />
        <span class="font-medium max-sm:sr-only">{{ t('viewSave.changed') }}</span>
      </p>
      <Button v-if="canSave" size="sm" class="h-7" :disabled="busy" @click="emit('save')">
        <Check class="size-3.5" aria-hidden="true" />{{ t('common.save') }}
      </Button>
      <Button v-else size="sm" class="h-7" :disabled="busy" @click="emit('save-as-new')">
        {{ t('view.saveAsNew') }}
      </Button>
    </template>
    <Button
      v-if="autosave && autosaveStatus === 'error'"
      size="sm"
      variant="outline"
      class="h-7"
      :disabled="busy"
      @click="emit('save')"
    >
      {{ t('common.retry') }}
    </Button>
    <Popover
      v-model:open="menu"
      :label="t('viewSave.optionsLabel')"
      align="end"
      panel-class="w-72"
      :trigger-class="`${ghost} max-sm:size-11 max-sm:justify-center max-sm:px-0`"
    >
      <template #trigger
        ><span class="max-xl:sr-only">{{ t('viewSave.options') }}</span
        ><ChevronDown class="size-3.5" aria-hidden="true"
      /></template>
      <div class="grid gap-1">
        <p v-if="isProtected" class="ds-caption text-fg-secondary">
          {{ t('viewSave.protected') }}
        </p>
        <label
          v-if="canSave"
          class="flex min-h-9 cursor-pointer items-center justify-between gap-3 rounded px-1"
        >
          <span>
            {{ t('viewSave.automatic') }}
            <span class="ds-caption block text-fg-tertiary">{{ t('viewSave.automaticHint') }}</span>
          </span>
          <Switch :model-value="autosave" @update:model-value="emit('autosave', $event)" />
        </label>
        <button
          type="button"
          class="min-h-9 rounded px-1 text-left hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none disabled:opacity-50"
          :disabled="busy"
          @click="fromMenu('save-as-new')"
        >
          {{ t('view.saveAsNew') }}
        </button>
        <button
          type="button"
          class="flex min-h-9 items-center gap-2 rounded px-1 text-left hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none disabled:opacity-50"
          :disabled="!dirty"
          @click="fromMenu('revert')"
        >
          <Undo2 class="size-3.5" aria-hidden="true" />{{ t('viewSave.discard') }}
        </button>
      </div>
    </Popover>
  </div>
</template>
