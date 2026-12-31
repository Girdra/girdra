<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(defineProps<{ text: string; lines?: 1 | 2 | 3 }>(), { lines: 1 })

// `min-w-0` laisse le texte rétrécir dans un parent flex ; le texte complet reste en infobulle.
// Classes écrites en entier : Tailwind ne détecte pas les noms construits.
const clamp = computed(
  () =>
    ({ 1: 'truncate', 2: 'line-clamp-2 break-words', 3: 'line-clamp-3 break-words' })[props.lines],
)
</script>

<template>
  <span :class="['block min-w-0', clamp]" :title="text">{{ text }}</span>
</template>
