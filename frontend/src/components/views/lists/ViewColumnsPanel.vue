<script setup lang="ts">
import { computed } from 'vue'
import { ChevronDown, ChevronUp, Plus } from '@/components/icons'
import { Checkbox } from '@/components/ui/checkbox'
import type { OrganizationField } from '@/lib/api'
import { fieldColumn, fieldLabel } from '@/lib/customFields'
import { COLUMN_LABELS } from '@/lib/listViews'
import { t } from '@/i18n'

/** Visible columns of a view: item properties and custom fields, at least one. */
const props = defineProps<{ columns: string[]; fields: OrganizationField[] }>()
const emit = defineEmits<{ 'update:columns': [columns: string[]]; 'add-field': [] }>()

const available = computed(() => [
  ...Object.entries(COLUMN_LABELS),
  ...props.fields.map((field) => [fieldColumn(field.id), fieldLabel(field)] as [string, string]),
])
function toggle(field: string) {
  const next = props.columns.includes(field)
    ? props.columns.filter((column) => column !== field)
    : available.value.map(([id]) => id).filter((id) => id === field || props.columns.includes(id))
  if (next.length) emit('update:columns', next)
}
function move(field: string, delta: -1 | 1) {
  const index = props.columns.indexOf(field)
  const target = index + delta
  if (index < 0 || target < 0 || target >= props.columns.length) return
  const next = [...props.columns]
  ;[next[index], next[target]] = [next[target]!, next[index]!]
  emit('update:columns', next)
}
</script>

<template>
  <fieldset class="grid gap-1">
    <legend class="ds-caption mb-1 font-medium text-fg-secondary">
      {{ t('viewColumns.visible') }}
    </legend>
    <div
      v-for="[field, label] in available"
      :key="field"
      class="flex min-w-0 items-center gap-2 py-0.5"
    >
      <label class="flex min-w-0 flex-1 cursor-pointer items-center gap-2">
        <Checkbox
          :model-value="columns.includes(field)"
          :disabled="columns.length === 1 && columns.includes(field)"
          @update:model-value="toggle(field)"
        />
        <span class="min-w-0 truncate" :title="label">{{ label }}</span>
      </label>
      <span class="ml-auto flex shrink-0 gap-0.5">
        <button
          type="button"
          class="grid size-11 place-items-center rounded hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none disabled:opacity-40 sm:size-7"
          :disabled="columns.indexOf(field) <= 0"
          :aria-label="t('viewColumns.moveUp', { name: label })"
          @click="move(field, -1)"
        >
          <ChevronUp class="size-3.5" aria-hidden="true" />
        </button>
        <button
          type="button"
          class="grid size-11 place-items-center rounded hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none disabled:opacity-40 sm:size-7"
          :disabled="columns.indexOf(field) < 0 || columns.indexOf(field) >= columns.length - 1"
          :aria-label="t('viewColumns.moveDown', { name: label })"
          @click="move(field, 1)"
        >
          <ChevronDown class="size-3.5" aria-hidden="true" />
        </button>
      </span>
    </div>
    <button
      type="button"
      class="mt-1 flex items-center gap-1.5 rounded-md border border-line-input px-2 py-1.5 text-left hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
      @click="emit('add-field')"
    >
      <Plus class="size-3.5" aria-hidden="true" /> {{ t('viewColumns.newField') }}
    </button>
  </fieldset>
</template>
