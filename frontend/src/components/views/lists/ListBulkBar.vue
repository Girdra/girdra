<script setup lang="ts">
import { Archive, Unlink, X } from '@lucide/vue'
import { computed, ref, watch } from 'vue'
import SelectField from '@/components/ds/SelectField.vue'
import FieldOptions from '@/components/views/lists/FieldOptions.vue'
import Button from '@/components/ui/Button.vue'
import PriorityFlag from '@/components/ds/PriorityFlag.vue'
import { PRIORITY_PROVENANCE, priorityLevel } from '@/lib/priority'
import RelationPicker from '@/components/views/lists/RelationPicker.vue'
import type { CustomValue, ListStatus, OrganizationField } from '@/lib/api'
import { fieldValueFrom } from '@/lib/customFields'

const props = defineProps<{
  count: number
  statuses: ListStatus[]
  types: string[]
  fields: OrganizationField[]
  busy?: boolean
}>()
const emit = defineEmits<{
  apply: [fieldId: string, value: string | boolean | CustomValue | null]
  detach: []
  archive: []
  clear: []
}>()

const fieldId = ref('')
const draft = ref('')
const checked = ref(false)
const selectedOptions = ref<string[]>([])
const relation = ref<CustomValue | undefined>()
const standardFields = [
  { id: 'title', label: 'Titre', type: 'text' },
  { id: 'description', label: 'Description', type: 'textarea' },
  { id: 'status', label: 'Statut', type: 'status' },
  { id: 'type', label: 'Type de tâche', type: 'taskType' },
  { id: 'dueAt', label: 'Échéance', type: 'date' },
  { id: 'owner', label: 'Responsable', type: 'text' },
]
const customField = computed(() => props.fields.find((field) => field.id === fieldId.value))
const selectedType = computed(
  () =>
    customField.value?.type ??
    standardFields.find((field) => field.id === fieldId.value)?.type ??
    '',
)
const options = computed(() => customField.value?.options ?? [])
const canApply = computed(
  () =>
    Boolean(fieldId.value) &&
    (!['status', 'taskType'].includes(selectedType.value) || Boolean(draft.value)),
)
watch(fieldId, () => {
  draft.value = ''
  checked.value = false
  selectedOptions.value = []
  relation.value = undefined
})

function apply() {
  const field = customField.value
  if (field?.type === 'relation') {
    emit('apply', field.id, relation.value ?? null)
  } else if (field?.type === 'checkbox') {
    emit('apply', field.id, checked.value)
  } else if (field?.type === 'multi-select' || field?.type === 'tags') {
    emit('apply', field.id, { type: field.type, options: selectedOptions.value })
  } else if (field) {
    const value = fieldValueFrom(field, draft.value)
    if (value !== undefined) emit('apply', field.id, value)
  } else if (fieldId.value) {
    emit('apply', fieldId.value, draft.value)
  }
}
</script>

<template>
  <div
    role="region"
    aria-label="Actions groupées"
    class="sticky bottom-3 z-10 mx-auto flex w-fit max-w-full flex-wrap items-center gap-2 rounded-xl border bg-raised px-3 py-2 shadow-md"
  >
    <p class="ds-body-sm-strong" role="status">
      {{ count }} {{ count > 1 ? 'éléments sélectionnés' : 'élément sélectionné' }}
    </p>
    <SelectField
      v-model="fieldId"
      aria-label="Champ à modifier pour la sélection"
      class="h-8 w-auto"
      :disabled="busy"
      :options="[
        { value: '', label: 'Modifier un champ…' },
        ...standardFields.map((field) => ({ value: field.id, label: field.label })),
        ...fields.map((field) => ({ value: field.id, label: field.name })),
      ]"
    />
    <SelectField
      v-if="selectedType === 'status'"
      v-model="draft"
      aria-label="Nouveau statut"
      class="h-8 w-auto"
      :disabled="busy"
      :options="[
        { value: '', label: 'Choisir un statut…' },
        ...statuses.map((status) => ({ value: status.name, label: status.name })),
      ]"
    />
    <SelectField
      v-else-if="selectedType === 'taskType'"
      v-model="draft"
      aria-label="Nouveau type de tâche"
      class="h-8 w-auto"
      :disabled="busy"
      :options="[
        { value: '', label: 'Choisir un type…' },
        ...types.map((type) => ({ value: type, label: type })),
      ]"
    />
    <SelectField
      v-else-if="selectedType === 'select'"
      v-model="draft"
      :aria-label="`Nouvelle valeur pour ${customField?.name ?? 'le champ'}`"
      class="h-8 w-auto"
      :disabled="busy"
      :options="[
        { value: '', label: 'Effacer la valeur' },
        ...options.map((option) => ({ value: option, label: option })),
      ]"
    />
    <PriorityFlag
      v-if="customField?.provenance === PRIORITY_PROVENANCE && draft"
      :label="draft"
      :level="priorityLevel(customField.options, draft)"
    />
    <FieldOptions
      v-else-if="selectedType === 'multi-select' || selectedType === 'tags'"
      :options="options"
      :selected="selectedOptions"
      :label="`Valeurs de ${customField?.name}`"
      :readonly="busy"
      @change="selectedOptions = $event"
    />
    <RelationPicker
      v-else-if="selectedType === 'relation'"
      :value="relation"
      :label="customField?.name ?? 'relation'"
      :readonly="busy"
      @change="relation = $event ?? undefined"
    />
    <label v-else-if="selectedType === 'checkbox'" class="flex items-center gap-1.5 text-sm">
      <input v-model="checked" type="checkbox" :disabled="busy" />Oui
    </label>
    <input
      v-else-if="selectedType === 'date'"
      v-model="draft"
      type="date"
      aria-label="Nouvelle échéance ou date"
      class="h-8 rounded-md border border-line-input bg-surface px-2 text-sm"
      :disabled="busy"
    />
    <textarea
      v-else-if="selectedType === 'textarea'"
      v-model="draft"
      aria-label="Nouvelle description"
      placeholder="Description commune…"
      rows="1"
      class="h-8 min-w-40 rounded-md border border-line-input bg-surface px-2 py-1 text-sm"
      :disabled="busy"
    />
    <input
      v-else-if="
        selectedType &&
        !['select', 'status', 'taskType', 'multi-select', 'tags'].includes(selectedType)
      "
      v-model="draft"
      :type="selectedType === 'number' || selectedType === 'amount' ? 'number' : 'text'"
      :step="selectedType === 'amount' ? '0.01' : 'any'"
      :aria-label="`Nouvelle valeur pour ${customField?.name ?? selectedType}`"
      :placeholder="selectedType === 'amount' ? 'Montant en euros' : 'Nouvelle valeur…'"
      class="h-8 w-36 rounded-md border border-line-input bg-surface px-2 text-sm"
      :disabled="busy"
    />
    <Button v-if="fieldId" variant="outline" size="sm" :disabled="busy || !canApply" @click="apply">
      Appliquer
    </Button>
    <Button variant="outline" size="sm" :disabled="busy" @click="emit('detach')">
      <Unlink class="size-3.5" aria-hidden="true" />Détacher du parent
    </Button>
    <Button variant="outline" size="sm" :disabled="busy" @click="emit('archive')">
      <Archive class="size-3.5" aria-hidden="true" />Archiver
    </Button>
    <Button variant="ghost" size="sm" :disabled="busy" @click="emit('clear')">
      <X class="size-3.5" aria-hidden="true" />Désélectionner
    </Button>
  </div>
</template>
