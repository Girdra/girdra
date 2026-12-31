<script setup lang="ts">
import { computed } from 'vue'
import { RENDER_STEP } from '@/lib/renderWindow'
import { t } from '@/i18n'

/** End of a truncated list: the remaining rows are only mounted on demand. */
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
    {{ t('rows.showMore', { number: next }) }}
    <span class="text-fg-tertiary">{{ t('rows.remaining', { number: remaining }) }}</span>
  </button>
</template>
