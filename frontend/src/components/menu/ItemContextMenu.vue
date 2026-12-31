<script setup lang="ts">
import { ContextMenu, ContextMenuContent, ContextMenuTrigger } from '@/components/ui/context-menu'
import { handsFocusOff, type MenuEntry } from '@/lib/itemMenu'
import MenuEntries from './MenuEntries.vue'

/** Same menu as “⋯”, opened with a right click (or the Menu key) on the wrapped content. */
defineProps<{ entries: MenuEntry[]; label: string; disabled?: boolean }>()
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
  <ContextMenu>
    <ContextMenuTrigger as-child :disabled="disabled"><slot /></ContextMenuTrigger>
    <ContextMenuContent
      :aria-label="label"
      class="w-64 max-w-[calc(100vw-1rem)]"
      @close-auto-focus="afterClose"
    >
      <MenuEntries kit="context" :entries="entries" @select="choose" />
    </ContextMenuContent>
  </ContextMenu>
</template>
