<script setup lang="ts">
import { PopoverContent, PopoverPortal, PopoverRoot, PopoverTrigger } from 'reka-ui'
import { cn } from '@/lib/utils'

/**
 * Button and floating panel. The panel is rendered in a portal of the `body`: a bar that scrolls or
 * hides its overflow does not cut it.
 */
defineProps<{
  label: string
  /**
   * Accessible name of the button when its visible text goes beyond `label` (counter, value): it
   * must contain that text.
   */
  triggerLabel?: string
  panelClass?: string
  triggerClass?: string
  align?: 'start' | 'end'
}>()
const open = defineModel<boolean>('open', { default: false })
</script>

<template>
  <PopoverRoot v-model:open="open">
    <PopoverTrigger as-child>
      <button
        type="button"
        :aria-label="triggerLabel ?? label"
        :title="triggerLabel ?? label"
        :class="
          cn(
            'ds-body-sm inline-flex h-8 shrink-0 items-center gap-1.5 rounded-lg border border-line-input bg-surface px-2.5 font-medium hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none data-[state=open]:bg-selected data-[state=open]:text-fg-brand',
            triggerClass,
          )
        "
      >
        <slot name="trigger" />
      </button>
    </PopoverTrigger>
    <PopoverPortal>
      <PopoverContent
        :align="align ?? 'start'"
        :side-offset="4"
        :aria-label="label"
        :class="
          cn(
            'z-50 max-h-(--reka-popover-content-available-height) min-w-56 max-w-[calc(100vw-1rem)] overflow-y-auto rounded-lg border bg-popover p-3 text-sm text-popover-foreground shadow-lg outline-none data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:animate-in data-[state=open]:fade-in-0',
            panelClass,
          )
        "
      >
        <slot :close="() => (open = false)" />
      </PopoverContent>
    </PopoverPortal>
  </PopoverRoot>
</template>
