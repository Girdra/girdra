<script setup lang="ts">
import { Ellipsis } from '@/components/icons'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { handsFocusOff, type MenuEntry } from '@/lib/itemMenu'
import { cn } from '@/lib/utils'
import MenuEntries from './MenuEntries.vue'

/**
 * “⋯” button of a row, a card or a node of the tree. Always visible on touch screens, otherwise on
 * hover and focus: the parent has the `group` class for this.
 */
defineProps<{ label: string; entries: MenuEntry[]; class?: string }>()
const emit = defineEmits<{ select: [id: string] }>()
// A choice that moves the focus elsewhere (input, dialog) is emitted once the menu is closed: while
// it is mounted (exit animation included), its focus trap would take the focus back.
let pending: string | null = null
function choose(id: string) {
  if (handsFocusOff(id)) pending = id
  else emit('select', id)
}
function afterClose(event: Event) {
  if (!pending) return
  const id = pending
  pending = null
  // The host screen places the focus: the menu does not give it back to its trigger.
  event.preventDefault()
  setTimeout(() => emit('select', id), 0)
}
</script>

<template>
  <DropdownMenu>
    <DropdownMenuTrigger as-child>
      <button
        type="button"
        :aria-label="label"
        data-no-drag
        :class="
          cn(
            'grid size-7 shrink-0 place-items-center rounded-md text-ic-secondary hover:bg-hover hover:text-foreground focus-visible:shadow-focus focus-visible:outline-none',
            'pointer-fine:opacity-0 pointer-fine:group-hover:opacity-100 pointer-fine:group-focus-within:opacity-100 pointer-fine:data-[state=open]:opacity-100',
            $props.class,
          )
        "
        @click.stop
        @keydown.stop
      >
        <Ellipsis class="size-4" aria-hidden="true" />
      </button>
    </DropdownMenuTrigger>
    <DropdownMenuContent
      loop
      align="end"
      :aria-label="label"
      class="w-64 max-w-[calc(100vw-1rem)]"
      @click.stop
      @close-auto-focus="afterClose"
    >
      <MenuEntries kit="dropdown" :entries="entries" @select="choose" />
    </DropdownMenuContent>
  </DropdownMenu>
</template>
