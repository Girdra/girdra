<script setup lang="ts">
import { computed } from 'vue'
import { Plus, Trash2 } from '@/components/icons'
import SelectField from '@/components/ds/SelectField.vue'
import Button from '@/components/ui/Button.vue'
import type { OrganizationField } from '@/lib/api'
import { fieldColumn } from '@/lib/customFields'
import { MAX_SORTS, SORT_LABELS, nextSortField, type ViewSort } from '@/lib/listViews'
import { t } from '@/i18n'

/**
 * Multiple sort of a view: up to three criteria, properties or custom fields, applied in order.
 * “Order” (the manual order of the list) is the default sort: it is not offered.
 */
const props = defineProps<{ sorts: ViewSort[]; fields: OrganizationField[] }>()
const emit = defineEmits<{ 'update:sorts': [sorts: ViewSort[]] }>()

const sortFields = computed(() => [
  ...Object.entries(SORT_LABELS),
  ...props.fields.map((field) => [fieldColumn(field.id), field.name] as [string, string]),
])
const directions = [
  { value: 'asc', label: t('viewSort.ascending') },
  { value: 'desc', label: t('viewSort.descending') },
]
const patch = (sorts: ViewSort[]) => emit('update:sorts', sorts)
const update = (index: number, change: Partial<ViewSort>) =>
  patch(props.sorts.map((sort, position) => (position === index ? { ...sort, ...change } : sort)))
const nextField = computed(() =>
  nextSortField(
    props.sorts,
    sortFields.value.map(([id]) => id),
  ),
)
function add() {
  if (nextField.value && props.sorts.length < MAX_SORTS)
    patch([...props.sorts, { field: nextField.value, direction: 'asc' }])
}
const remove = (index: number) => patch(props.sorts.filter((_, position) => position !== index))
/** Fields of a criterion: its own, and those that no other criterion uses. */
const available = (index: number) =>
  sortFields.value
    .filter(
      ([id]) =>
        id === props.sorts[index]!.field ||
        (id !== 'order' && !props.sorts.some((sort) => sort.field === id)),
    )
    .map(([value, label]) => ({ value, label }))
</script>

<template>
  <div class="space-y-3">
    <p v-if="!sorts.length" class="text-fg-secondary">{{ t('viewSort.listOrder') }}</p>
    <ol v-else class="space-y-2">
      <!-- Key by position: changing the field of a criterion keeps the row, and the focus. -->
      <li v-for="(sort, index) in sorts" :key="index" class="flex items-center gap-2">
        <span class="ds-caption w-9 shrink-0 whitespace-nowrap text-fg-secondary">{{
          index === 0 ? t('viewSort.by') : t('viewSort.then')
        }}</span>
        <SelectField
          class="h-8 min-w-0 flex-1 md:h-8"
          :aria-label="t('viewSort.fieldOf', { number: index + 1 })"
          :model-value="sort.field"
          :options="available(index)"
          @update:model-value="update(index, { field: $event })"
        />
        <SelectField
          class="h-8 w-32 shrink-0 md:h-8"
          :aria-label="t('viewSort.directionOf', { number: index + 1 })"
          :model-value="sort.direction"
          :options="directions"
          @update:model-value="update(index, { direction: $event === 'desc' ? 'desc' : 'asc' })"
        />
        <Button
          variant="ghost"
          size="icon"
          class="size-8 shrink-0"
          :aria-label="t('viewSort.delete', { number: index + 1 })"
          @click="remove(index)"
        >
          <Trash2 class="size-4" aria-hidden="true" />
        </Button>
      </li>
    </ol>
    <div class="flex justify-between gap-2">
      <Button
        variant="outline"
        size="sm"
        :disabled="sorts.length >= MAX_SORTS || !nextField"
        @click="add"
      >
        <Plus class="size-3.5" aria-hidden="true" />{{ t('viewSort.add') }}
      </Button>
      <Button v-if="sorts.length" variant="ghost" size="sm" @click="patch([])">{{
        t('viewFilter.clearAll')
      }}</Button>
    </div>
  </div>
</template>
