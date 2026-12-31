<script setup lang="ts">
import { computed } from 'vue'
import { RENDER_STEP } from '@/lib/renderWindow'

/** Fin d'une liste tronquée : les lignes restantes ne sont montées qu'à la demande. */
const props = defineProps<{ shown: number; total: number }>()
defineEmits<{ more: [] }>()
const remaining = computed(() => props.total - props.shown)
const next = computed(() => Math.min(RENDER_STEP, remaining.value))
</script>

<template>
  <button
    type="button"
    class="ds-body-sm w-full rounded-md px-2 py-2 text-left text-fg-secondary hover:bg-hover hover:text-foreground focus-visible:shadow-focus focus-visible:outline-none"
    @click="$emit('more')"
  >
    Afficher {{ next }} de plus
    <span class="text-fg-tertiary">({{ remaining }} restant{{ remaining > 1 ? 's' : '' }})</span>
  </button>
</template>
