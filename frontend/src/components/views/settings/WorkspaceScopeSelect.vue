<script setup lang="ts">
import SelectField from '@/components/ds/SelectField.vue'
import { computed } from 'vue'
import { useWorkspace } from '@/composables/useWorkspace'
import { activeWorkspaceId, setActiveWorkspace } from '@/lib/workspaceScope'

/** Choix de l'espace dont on règle les types ou les modèles ; masqué tant qu'il n'y en a qu'un. */
const workspace = useWorkspace()
const spaces = computed(() => workspace.spaces.value.filter((space) => !space.archivedAt))
</script>

<template>
  <label v-if="spaces.length > 1" class="ds-body-sm flex flex-wrap items-center gap-2">
    <span class="text-fg-secondary">Espace</span>
    <SelectField
      :model-value="activeWorkspaceId"
      aria-label="Espace de travail"
      :options="spaces.map((space) => ({ value: space.id, label: space.name }))"
      @update:model-value="setActiveWorkspace"
    />
  </label>
</template>
