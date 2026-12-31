<script setup lang="ts">
import SelectField from '@/components/ds/SelectField.vue'
import { computed } from 'vue'
import { useWorkspace } from '@/composables/useWorkspace'
import { activeWorkspaceId, setActiveWorkspace } from '@/lib/workspaceScope'
import { t } from '@/i18n'

/** Choice of the space whose types or templates are being set; hidden while there is only one. */
const workspace = useWorkspace()
const spaces = computed(() => workspace.spaces.value.filter((space) => !space.archivedAt))
</script>

<template>
  <label v-if="spaces.length > 1" class="ds-body-sm flex flex-wrap items-center gap-2">
    <span class="text-fg-secondary">{{ t('common.space') }}</span>
    <SelectField
      :model-value="activeWorkspaceId"
      :aria-label="t('hierarchy.space.placeholder')"
      :options="spaces.map((space) => ({ value: space.id, label: space.name }))"
      @update:model-value="setActiveWorkspace"
    />
  </label>
</template>
