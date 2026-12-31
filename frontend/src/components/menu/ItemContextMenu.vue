<script setup lang="ts">
import { ContextMenu, ContextMenuContent, ContextMenuTrigger } from '@/components/ui/context-menu'
import { handsFocusOff, type MenuEntry } from '@/lib/itemMenu'
import MenuEntries from './MenuEntries.vue'

/** Même menu que « ⋯ », ouvert au clic droit (ou à la touche Menu) sur le contenu enveloppé. */
defineProps<{ entries: MenuEntry[]; label: string; disabled?: boolean }>()
const emit = defineEmits<{ select: [id: string] }>()
// Un choix qui place le focus ailleurs (saisie, fenêtre) est émis une fois le menu refermé : tant
// qu'il est monté (animation de sortie comprise), son piège à focus reprendrait le focus.
let pending: string | null = null
function choose(id: string) {
  if (handsFocusOff(id)) pending = id
  else emit('select', id)
}
function afterClose(event: Event) {
  if (!pending) return
  const id = pending
  pending = null
  // L'écran hôte place le focus : le menu ne le rend pas à son déclencheur.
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
