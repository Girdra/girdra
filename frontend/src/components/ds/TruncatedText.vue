<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(defineProps<{ text: string; lines?: 1 | 2 | 3 }>(), { lines: 1 })

// `min-w-0` lets the text shrink in a flex parent; the full text stays in a tooltip. Classes are
// written in full: Tailwind does not detect built names.
const clamp = computed(
  () =>
    ({ 1: 'truncate', 2: 'line-clamp-2 break-words', 3: 'line-clamp-3 break-words' })[props.lines],
)
</script>

<template>
  <span :class="['block min-w-0', clamp]" :title="text">{{ text }}</span>
</template>
