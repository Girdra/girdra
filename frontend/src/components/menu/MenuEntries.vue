<script setup lang="ts">
import { computed } from 'vue'
import {
  ContextMenuCheckboxItem,
  ContextMenuItem,
  ContextMenuSeparator,
  ContextMenuSub,
  ContextMenuSubContent,
  ContextMenuSubTrigger,
} from '@/components/ui/context-menu'
import {
  DropdownMenuCheckboxItem,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
} from '@/components/ui/dropdown-menu'
import type { MenuEntry } from '@/lib/itemMenu'

/**
 * Rend les entrées d'un menu avec les primitives du menu déroulant (« ⋯ ») ou du menu
 * contextuel (clic droit) : les deux affichent exactement les mêmes choix.
 */
const props = defineProps<{ entries: MenuEntry[]; kit: 'dropdown' | 'context' }>()
const emit = defineEmits<{ select: [id: string] }>()

const KITS = {
  dropdown: {
    Item: DropdownMenuItem,
    Checkbox: DropdownMenuCheckboxItem,
    Separator: DropdownMenuSeparator,
    Sub: DropdownMenuSub,
    SubTrigger: DropdownMenuSubTrigger,
    SubContent: DropdownMenuSubContent,
  },
  context: {
    Item: ContextMenuItem,
    Checkbox: ContextMenuCheckboxItem,
    Separator: ContextMenuSeparator,
    Sub: ContextMenuSub,
    SubTrigger: ContextMenuSubTrigger,
    SubContent: ContextMenuSubContent,
  },
}
const kit = computed(() => KITS[props.kit])
const DANGER =
  'text-fg-danger focus:bg-danger-subtle focus:text-fg-danger [&_svg:not([class*=text-])]:text-fg-danger'
</script>

<template>
  <template v-for="entry in entries" :key="entry.id">
    <component :is="kit.Separator" v-if="entry.kind === 'separator'" />

    <component :is="kit.Sub" v-else-if="entry.kind === 'sub'">
      <component
        :is="kit.SubTrigger"
        :disabled="entry.disabled"
        :title="entry.reason"
        :data-entry="entry.id"
      >
        <component :is="entry.icon" v-if="entry.icon" aria-hidden="true" />
        <span class="min-w-0 flex-1">
          <span class="block truncate">{{ entry.label }}</span>
          <span v-if="entry.reason" class="block text-xs whitespace-normal text-muted-foreground">{{
            entry.reason
          }}</span>
        </span>
      </component>
      <component :is="kit.SubContent" class="w-56 max-w-[calc(100vw-1rem)]">
        <component
          :is="kit.Checkbox"
          v-for="option in entry.options"
          :key="option.id"
          :model-value="Boolean(option.checked)"
          :disabled="option.disabled"
          :data-entry="option.id"
          @select="emit('select', option.id)"
        >
          <span class="min-w-0 flex-1 truncate" :title="option.label">{{ option.label }}</span>
        </component>
      </component>
    </component>

    <component
      :is="kit.Item"
      v-else
      :disabled="entry.disabled"
      :title="entry.reason"
      :data-entry="entry.id"
      :variant="entry.danger ? 'destructive' : 'default'"
      :class="entry.danger ? DANGER : undefined"
      @select="emit('select', entry.id)"
    >
      <component :is="entry.icon" v-if="entry.icon" aria-hidden="true" />
      <span class="min-w-0 flex-1">
        <span class="block truncate">{{ entry.label }}</span>
        <span v-if="entry.reason" class="block text-xs whitespace-normal text-muted-foreground">{{
          entry.reason
        }}</span>
      </span>
      <span v-if="entry.shortcut" class="ds-caption ml-2 shrink-0 text-fg-tertiary">{{
        entry.shortcut
      }}</span>
    </component>
  </template>
</template>
