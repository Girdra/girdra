<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import SelectField from '@/components/ds/SelectField.vue'
import Modal from '@/components/ui/Modal.vue'
import type { FieldInput, OrganizationField } from '@/lib/api'
import { FIELD_TYPES } from '@/lib/customFields'

const props = defineProps<{
  open: boolean
  field?: OrganizationField | null
  busy?: boolean
  error?: string
}>()
const emit = defineEmits<{ close: []; submit: [field: FieldInput] }>()

const name = ref('')
const type = ref('text')
const optionsText = ref('')
watch(
  () => props.open,
  (open) => {
    if (!open) return
    name.value = props.field?.name ?? ''
    type.value = props.field?.type ?? 'text'
    optionsText.value = props.field?.options?.join('\n') ?? ''
  },
)

const options = computed(() => [
  ...new Set(
    optionsText.value
      .split(/[\n,;]/)
      .map((option) => option.trim())
      .filter(Boolean),
  ),
])
const hint = computed(() =>
  type.value === 'tags'
    ? 'Un catalogue partagé par tous les éléments de cette liste.'
    : (FIELD_TYPES.find((entry) => entry.type === type.value)?.hint ?? ''),
)
const problem = computed(() => {
  if (!name.value.trim()) return ''
  if (['select', 'multi-select'].includes(type.value) && !options.value.length)
    return 'Ajoutez au moins un choix.'
  return ''
})
const canSubmit = computed(() => Boolean(name.value.trim()) && !problem.value && !props.busy)

function submit() {
  if (!canSubmit.value) return
  emit('submit', {
    name: name.value.trim(),
    type: type.value,
    ...(['select', 'multi-select', 'tags'].includes(type.value) ? { options: options.value } : {}),
  })
}
</script>

<template>
  <Modal
    :open="open"
    :title="field ? `Modifier le champ « ${field.name} »` : 'Nouveau champ'"
    :description="
      field
        ? 'Le nom et les choix sont utilisés par les éléments et les vues de la liste.'
        : 'Il sera disponible pour tous les éléments de la liste.'
    "
    @close="emit('close')"
  >
    <form class="grid gap-4" @submit.prevent="submit">
      <label class="grid gap-1 text-sm">
        <span class="font-medium">Nom du champ</span>
        <input
          v-model="name"
          data-autofocus
          required
          maxlength="60"
          placeholder="Ex. Budget, Priorité, Fournisseur"
          :disabled="type === 'tags'"
          class="rounded-md border bg-background px-3 py-2 text-sm"
        />
      </label>
      <div class="grid gap-1 text-sm">
        <label for="field-type" class="font-medium">Type</label>
        <SelectField
          id="field-type"
          v-model="type"
          :disabled="Boolean(field)"
          :options="FIELD_TYPES.map((entry) => ({ value: entry.type, label: entry.label }))"
        />
        <span id="field-type-hint" class="text-xs text-muted-foreground">{{ hint }}</span>
      </div>
      <label
        v-if="type === 'select' || type === 'multi-select' || type === 'tags'"
        class="grid gap-1 text-sm"
      >
        <span class="font-medium">{{
          type === 'tags' ? 'Tags de la liste' : 'Choix possibles'
        }}</span>
        <textarea
          v-model="optionsText"
          rows="3"
          placeholder="Un choix par ligne : Basse, Normale, Haute"
          class="rounded-md border bg-background px-3 py-2 text-sm"
        />
      </label>
      <p v-if="problem || error" role="alert" class="text-sm text-destructive">
        {{ problem || error }}
      </p>
      <div class="flex justify-end gap-2">
        <button type="button" class="rounded-md border px-4 py-2 text-sm" @click="emit('close')">
          Annuler
        </button>
        <button
          type="submit"
          :disabled="!canSubmit"
          class="rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground disabled:opacity-50"
        >
          {{ busy ? 'Création…' : 'Créer le champ' }}
        </button>
      </div>
    </form>
  </Modal>
</template>
