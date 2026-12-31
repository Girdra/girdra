<script setup lang="ts">
import SelectField from '@/components/ds/SelectField.vue'
import { computed, ref, watch } from 'vue'
import { Plus, Trash2 } from '@lucide/vue'
import Button from '@/components/ui/Button.vue'
import Modal from '@/components/ui/Modal.vue'
import ItemChecklists from '@/components/views/lists/ItemChecklists.vue'
import type { Checklist, ItemTemplate, ItemTemplateField, ItemTemplateInput } from '@/lib/api'
import { FIELD_TYPES } from '@/lib/customFields'
import { provenanceLabel } from '@/lib/itemTemplates'

/**
 * Création ou modification d'un modèle d'item : type, description, statut proposé et définitions
 * des champs. Chaque enregistrement crée une nouvelle version ; les items déjà créés ne changent pas.
 */
const props = defineProps<{
  open: boolean
  template: ItemTemplate | null
  /** Types proposés (noms) ; sans eux, le type se saisit librement. */
  types: string[]
  busy?: boolean
  error?: string
}>()
const emit = defineEmits<{ close: []; submit: [input: ItemTemplateInput] }>()

type Row = { key: number; name: string; type: string; options: string }
let nextKey = 0
const name = ref('')
const itemType = ref('task')
const description = ref('')
const defaultStatus = ref('')
const recurrenceFrequency = ref('')
const recurrenceInterval = ref(1)
const rows = ref<Row[]>([])
const checklists = ref<Checklist[]>([])

const rowOf = (field?: ItemTemplateField): Row => ({
  key: nextKey++,
  name: field?.name ?? '',
  type: field?.type ?? 'text',
  options: (field?.options ?? []).join(', '),
})

watch(
  () => [props.open, props.template] as const,
  ([open, template]) => {
    if (!open) return
    name.value = template?.name ?? ''
    itemType.value = template?.itemType || props.types[0] || 'task'
    description.value = template?.description ?? ''
    defaultStatus.value = template?.defaultStatus ?? ''
    recurrenceFrequency.value = template?.recurrenceFrequency ?? ''
    recurrenceInterval.value = template?.recurrenceInterval ?? 1
    checklists.value = structuredClone(template?.checklists ?? [])
    rows.value = [...(template?.fields ?? [])]
      .sort((a, b) => a.order - b.order)
      .map((field) => rowOf(field))
  },
  { immediate: true },
)

const trimmed = computed(() => name.value.trim())
const typeOptions = computed(() =>
  props.types.includes(itemType.value) || !itemType.value
    ? props.types
    : [...props.types, itemType.value],
)
const withChoices = (type: string) => type === 'select' || type === 'multi-select'

function submit() {
  if (!trimmed.value || props.busy) return
  const fields = rows.value
    .filter((row) => row.name.trim())
    .map((row, order) => ({
      name: row.name.trim(),
      type: row.type,
      order,
      options: withChoices(row.type)
        ? row.options
            .split(',')
            .map((option) => option.trim())
            .filter(Boolean)
        : [],
    }))
  emit('submit', {
    name: trimmed.value,
    itemType: itemType.value.trim() || 'task',
    description: description.value.trim(),
    defaultStatus: defaultStatus.value.trim(),
    fields,
    recurrenceFrequency: recurrenceFrequency.value as ItemTemplateInput['recurrenceFrequency'],
    recurrenceInterval: recurrenceFrequency.value ? recurrenceInterval.value : 0,
    checklists: checklists.value,
  })
}
const input = 'h-10 w-full min-w-0 rounded-md border border-line-input bg-surface px-3'
</script>

<template>
  <Modal
    :open="open"
    :title="template ? `Modifier le modèle « ${template.name} »` : 'Nouveau modèle'"
    description="Un modèle préremplit un nouvel élément ; tout reste modifiable avant la création."
    @close="emit('close')"
  >
    <form class="space-y-4" @submit.prevent="submit">
      <p
        v-if="template"
        class="ds-caption rounded-md bg-subtle px-3 py-2 break-words text-fg-secondary"
      >
        Version {{ template.version }} · {{ provenanceLabel(template) }}. Enregistrer crée la
        version {{ template.version + 1 }} ; les éléments déjà créés ne sont pas modifiés.
      </p>
      <label class="grid gap-1 text-sm">
        Nom du modèle
        <input v-model="name" autofocus required maxlength="120" :class="input" />
      </label>
      <div class="grid gap-3 sm:grid-cols-2">
        <label class="grid min-w-0 gap-1 text-sm">
          Type
          <SelectField
            v-if="typeOptions.length"
            v-model="itemType"
            aria-label="Type d’élément"
            :options="typeOptions.map((option) => ({ value: option, label: option }))"
          />
          <input v-else v-model="itemType" required maxlength="60" :class="input" />
        </label>
        <label class="grid min-w-0 gap-1 text-sm">
          Statut proposé
          <input
            v-model="defaultStatus"
            maxlength="60"
            placeholder="Premier statut de la liste"
            :class="input"
          />
        </label>
      </div>
      <label class="grid gap-1 text-sm">
        Description
        <textarea
          v-model="description"
          rows="3"
          maxlength="2000"
          class="w-full rounded-md border border-line-input bg-surface px-3 py-2"
        />
      </label>

      <fieldset class="grid gap-2 rounded-lg border border-line-subtle p-3">
        <legend class="px-1 text-sm">Récurrence proposée</legend>
        <p class="ds-caption text-fg-tertiary">
          Facultative. L’assistant logement crée une règle générique à partir de ces valeurs.
        </p>
        <div class="grid gap-3 sm:grid-cols-2">
          <label class="grid gap-1 text-sm">
            Fréquence
            <SelectField
              v-model="recurrenceFrequency"
              :class="input"
              :options="[
                { value: '', label: 'Aucune' },
                { value: 'daily', label: 'Quotidienne' },
                { value: 'weekly', label: 'Hebdomadaire' },
                { value: 'monthly', label: 'Mensuelle' },
                { value: 'yearly', label: 'Annuelle' },
              ]"
            />
          </label>
          <label v-if="recurrenceFrequency" class="grid gap-1 text-sm">
            Intervalle
            <input
              v-model.number="recurrenceInterval"
              type="number"
              min="1"
              max="120"
              required
              :class="input"
            />
          </label>
        </div>
      </fieldset>
      <ItemChecklists v-model="checklists" template />
      <fieldset class="grid gap-2">
        <legend class="mb-1 text-sm">Champs attendus</legend>
        <p v-if="!rows.length" class="ds-caption text-fg-tertiary">
          Aucun champ : le modèle ne prévoit que le type, le statut et la description.
        </p>
        <div
          v-for="(row, index) in rows"
          :key="row.key"
          class="grid min-w-0 grid-cols-[minmax(0,1fr)_auto] gap-2 rounded-lg border border-line-subtle p-2 sm:grid-cols-[minmax(0,1fr)_9rem_auto]"
        >
          <input
            v-model="row.name"
            maxlength="60"
            :aria-label="`Nom du champ ${index + 1}`"
            placeholder="Nom du champ"
            :class="input"
          />
          <SelectField
            v-model="row.type"
            :aria-label="`Type du champ ${index + 1}`"
            class="max-sm:col-span-2 max-sm:row-start-2"
            :options="FIELD_TYPES.map((entry) => ({ value: entry.type, label: entry.label }))"
          />
          <Button
            variant="ghost"
            size="icon"
            class="size-10"
            :aria-label="`Retirer le champ ${row.name || index + 1}`"
            @click="rows = rows.filter((entry) => entry.key !== row.key)"
          >
            <Trash2 class="size-4" aria-hidden="true" />
          </Button>
          <input
            v-if="withChoices(row.type)"
            v-model="row.options"
            :aria-label="`Choix du champ ${index + 1}`"
            placeholder="Choix séparés par des virgules"
            :class="[input, 'col-span-full']"
          />
        </div>
        <Button
          variant="outline"
          size="sm"
          class="justify-self-start"
          @click="rows = [...rows, rowOf()]"
        >
          <Plus class="size-3.5" aria-hidden="true" />Ajouter un champ
        </Button>
      </fieldset>

      <p v-if="error" role="alert" class="text-sm break-words text-fg-danger">{{ error }}</p>
      <div class="flex justify-end gap-2">
        <Button variant="outline" @click="emit('close')">Annuler</Button>
        <Button type="submit" :disabled="busy || !trimmed">
          {{ busy ? 'Enregistrement…' : template ? 'Enregistrer' : 'Créer le modèle' }}
        </Button>
      </div>
    </form>
  </Modal>
</template>
