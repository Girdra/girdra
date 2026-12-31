<script setup lang="ts">
import { computed } from 'vue'
import TypeChip from '@/components/ds/TypeChip.vue'
import { useTaskTypes } from '@/composables/useTaskTypes'
import { typeStyle } from '@/lib/taskTypes'

/** Puce du type d'un élément : nom, icône et couleur viennent de la configuration des types. */
const props = defineProps<{ name: string; compact?: boolean }>()
const { all } = useTaskTypes()
const style = computed(() => typeStyle(all.value, props.name))
</script>

<template>
  <TypeChip :name="style.label" :icon="style.icon" :tone="style.tone" :compact="compact" />
</template>
