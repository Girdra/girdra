<script setup lang="ts">
import type { Component } from 'vue'
import { Ellipsis } from '@/components/icons'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'

export type ActionMenuItem = {
  id: string
  label: string
  icon?: Component
  disabled?: boolean
  danger?: boolean
}

defineProps<{ label: string; items: ActionMenuItem[]; trigger?: Component }>()
const emit = defineEmits<{ select: [id: string] }>()
</script>

<template>
  <DropdownMenu>
    <DropdownMenuTrigger as-child>
      <button
        type="button"
        :aria-label="label"
        class="grid size-6 place-items-center rounded-md text-ic-secondary hover:bg-hover hover:text-foreground focus-visible:shadow-focus focus-visible:outline-none"
        @click.stop
      >
        <component :is="trigger ?? Ellipsis" class="size-4" aria-hidden="true" />
      </button>
    </DropdownMenuTrigger>
    <DropdownMenuContent loop align="end" :aria-label="label" class="w-56" @click.stop>
      <DropdownMenuItem
        v-for="item in items"
        :key="item.id"
        :disabled="item.disabled"
        :variant="item.danger ? 'destructive' : 'default'"
        @select="emit('select', item.id)"
      >
        <component :is="item.icon" v-if="item.icon" class="size-4 shrink-0" aria-hidden="true" />
        {{ item.label }}
      </DropdownMenuItem>
    </DropdownMenuContent>
  </DropdownMenu>
</template>
