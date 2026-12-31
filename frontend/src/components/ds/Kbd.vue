<script setup lang="ts">
import { cn } from '@/lib/utils'

const props = defineProps<{ class?: string }>()
</script>

<template>
  <kbd
    :class="
      cn(
        'ds-caption inline-flex h-5 min-w-5 shrink-0 items-center justify-center rounded border border-border bg-subtle px-1 font-sans text-fg-secondary',
        props.class,
      )
    "
    ><slot
  /></kbd>
</template>
