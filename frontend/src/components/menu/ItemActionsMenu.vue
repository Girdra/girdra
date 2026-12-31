<script setup lang="ts">
import { Ellipsis } from '@lucide/vue'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { handsFocusOff, type MenuEntry } from '@/lib/itemMenu'
import { cn } from '@/lib/utils'
import MenuEntries from './MenuEntries.vue'

/**
 * Bouton « ⋯ » d'une ligne, d'une carte ou d'un nœud de l'arborescence. Visible en permanence
 * au toucher, au survol et au focus sinon : le parent porte la classe `group` pour cela.
 */
defineProps<{ label: string; entries: MenuEntry[]; class?: string }>()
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
