<script setup lang="ts">
import { cn } from '@/lib/utils'

/** Title of a page: one `h1`, a quiet description and the actions on the right. */
const props = defineProps<{
  title: string
  description?: string
  class?: string
  display?: boolean
}>()
</script>

<template>
  <header :class="cn('flex min-w-0 items-start justify-between gap-4 border-b pb-4', props.class)">
    <div class="min-w-0">
      <h1 :class="display ? 'font-display text-3xl font-normal' : 'ds-title-md'" class="truncate">
        {{ title }}
      </h1>
      <p v-if="description" class="ds-body-sm mt-0.5 text-fg-secondary">{{ description }}</p>
    </div>
    <div v-if="$slots.default" class="flex shrink-0 items-center gap-2"><slot /></div>
  </header>
</template>
