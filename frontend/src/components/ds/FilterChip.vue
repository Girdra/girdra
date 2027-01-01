<script setup lang="ts">
import { cn } from '@/lib/utils'

/**
 * Toggle filter (status, list…): flat, with a hairline border. The pressed state is carried by the
 * brand tint, the border and `aria-pressed`, never by the colour alone.
 */
defineProps<{ pressed: boolean }>()
</script>

<template>
  <button
    type="button"
    :aria-pressed="pressed"
    :class="
      cn(
        'ds-caption inline-flex h-7 items-center gap-1.5 rounded-md border px-2.5 transition-colors',
        'focus-visible:outline-none focus-visible:shadow-focus',
        pressed
          ? 'border-line-brand bg-selected text-fg-brand'
          : 'border-border text-fg-secondary hover:bg-hover hover:text-foreground',
      )
    "
  >
    <slot />
  </button>
</template>
