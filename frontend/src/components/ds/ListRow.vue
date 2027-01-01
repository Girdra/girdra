<script setup lang="ts">
import { cn } from '@/lib/utils'

/**
 * Dense row of a list, Linear style: leading slot (status icon), title, trailing slot (status,
 * date). The row is a button when it opens something; rows are separated by hairlines.
 */
withDefaults(defineProps<{ interactive?: boolean }>(), { interactive: true })
</script>

<template>
  <li class="border-b border-line-subtle last:border-b-0">
    <component
      :is="interactive ? 'button' : 'div'"
      :type="interactive ? 'button' : undefined"
      :class="
        cn(
          'ds-body flex h-10 w-full min-w-0 items-center gap-3 px-3 text-left',
          interactive &&
            'transition-colors hover:bg-hover focus-visible:bg-hover focus-visible:outline-none focus-visible:shadow-focus',
        )
      "
    >
      <span v-if="$slots.leading" class="flex shrink-0 items-center"><slot name="leading" /></span>
      <span class="min-w-0 flex-1 truncate"><slot /></span>
      <span v-if="$slots.trailing" class="flex shrink-0 items-center gap-2 text-fg-secondary">
        <slot name="trailing" />
      </span>
    </component>
  </li>
</template>
