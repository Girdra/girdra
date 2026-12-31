<script setup lang="ts">
import { computed } from 'vue'
import { Plus, Trash2 } from '@lucide/vue'
import SelectField from '@/components/ds/SelectField.vue'
import Button from '@/components/ui/Button.vue'
import type { OrganizationField } from '@/lib/api'
import { fieldColumn } from '@/lib/customFields'
import { MAX_SORTS, SORT_LABELS, nextSortField, type ViewSort } from '@/lib/listViews'

/**
 * Tri multiple d'une vue : jusqu'à trois critères, propriétés ou champs personnalisés, appliqués
 * dans l'ordre. « Ordre » (l'ordre manuel de la liste) est le tri par défaut : il n'est pas proposé.
 */
const props = defineProps<{ sorts: ViewSort[]; fields: OrganizationField[] }>()
const emit = defineEmits<{ 'update:sorts': [sorts: ViewSort[]] }>()

const sortFields = computed(() => [
  ...Object.entries(SORT_LABELS),
  ...props.fields.map((field) => [fieldColumn(field.id), field.name] as [string, string]),
])
const directions = [
  { value: 'asc', label: 'Croissant' },
  { value: 'desc', label: 'Décroissant' },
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
/** Champs d'un critère : le sien, et ceux qu'aucun autre critère n'utilise. */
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
    <p v-if="!sorts.length" class="text-fg-secondary">Tri par ordre de la liste.</p>
    <ol v-else class="space-y-2">
      <!-- Clé par position : changer le champ d'un critère garde la ligne, et le focus. -->
      <li v-for="(sort, index) in sorts" :key="index" class="flex items-center gap-2">
        <span class="ds-caption w-9 shrink-0 whitespace-nowrap text-fg-secondary">{{
          index === 0 ? 'Par' : 'Puis'
        }}</span>
        <SelectField
          class="h-8 min-w-0 flex-1 md:h-8"
          :aria-label="`Champ du tri ${index + 1}`"
          :model-value="sort.field"
          :options="available(index)"
          @update:model-value="update(index, { field: $event })"
        />
        <SelectField
          class="h-8 w-32 shrink-0 md:h-8"
          :aria-label="`Sens du tri ${index + 1}`"
          :model-value="sort.direction"
          :options="directions"
          @update:model-value="update(index, { direction: $event === 'desc' ? 'desc' : 'asc' })"
        />
        <Button
          variant="ghost"
          size="icon"
          class="size-8 shrink-0"
          :aria-label="`Supprimer le tri ${index + 1}`"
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
        <Plus class="size-3.5" aria-hidden="true" />Ajouter un tri
      </Button>
      <Button v-if="sorts.length" variant="ghost" size="sm" @click="patch([])">Tout effacer</Button>
    </div>
  </div>
</template>
