<script setup lang="ts">
import SelectField from '@/components/ds/SelectField.vue'
import { computed, ref, watch } from 'vue'
import Button from '@/components/ui/Button.vue'
import Modal from '@/components/ui/Modal.vue'
import {
  api,
  type Checklist,
  type ItemTemplate,
  type OrganizationField,
  type OrganizationList,
} from '@/lib/api'
import { previewTemplate, usableTemplates } from '@/lib/itemTemplates'
import { copyChecklists } from '@/lib/checklists'

/**
 * Création express d'un élément : titre, liste et type. Les listes de projection (sans statuts,
 * miroirs d'une ressource métier) ne reçoivent pas d'éléments créés ici.
 */
const props = defineProps<{
  open: boolean
  lists: OrganizationList[]
  listId?: string
  type?: string
  /** Types configurés proposés ; sans eux, le type se saisit librement. */
  types?: string[]
  /** Modèles proposés : ils préremplissent type, titre, description et statut, tout reste modifiable. */
  templates?: ItemTemplate[]
  busy?: boolean
  error?: string
}>()
const emit = defineEmits<{
  close: []
  submit: [
    input: {
      listId: string
      type: string
      title: string
      /** Valeurs venues d'un modèle : description et statut (déjà connu de la liste). */
      description?: string
      status?: string
      /** Checklists du modèle, décochées et sans identifiant. */
      checklists?: Checklist[]
    },
  ]
}>()

const title = ref('')
const templateId = ref('')
const listFields = ref<OrganizationField[]>([])
const listId = ref('')
const type = ref('task')
const choices = computed(() => props.lists.filter((list) => !list.id.startsWith('system:')))
const trimmed = computed(() => title.value.trim())
const typeOptions = computed(() => {
  const names = props.types ?? []
  return names.length && !names.includes(type.value) && type.value ? [...names, type.value] : names
})

const templateChoices = computed(() => usableTemplates(props.templates ?? []))
const template = computed(() =>
  templateChoices.value.find((entry) => entry.id === templateId.value),
)
const targetList = computed(() => choices.value.find((list) => list.id === listId.value))
const preview = computed(() =>
  template.value
    ? previewTemplate(
        template.value,
        (targetList.value?.statuses ?? []).map((status) => status.name),
        listFields.value,
      )
    : undefined,
)

function pickTemplate(id: string) {
  templateId.value = id
  const picked = templateChoices.value.find((entry) => entry.id === id)
  if (!picked) return
  type.value = picked.itemType || type.value
  if (!trimmed.value) title.value = picked.name
}
// les champs de la liste visée disent lesquels des champs du modèle existent déjà
watch(
  () => [template.value?.id, listId.value] as const,
  async ([id, list]) => {
    listFields.value = []
    if (!id || !list) return
    try {
      const fields = await api.listOrganizationFields(list)
      if (listId.value === list) listFields.value = Array.isArray(fields) ? fields : []
    } catch {
      listFields.value = []
    }
  },
)

watch(
  () => props.open,
  (open) => {
    if (!open) return
    title.value = ''
    templateId.value = ''
    type.value = props.type || props.types?.[0] || 'task'
    const wanted = props.listId
    listId.value = choices.value.some((list) => list.id === wanted)
      ? wanted!
      : (choices.value[0]?.id ?? '')
  },
  { immediate: true },
)

function submit() {
  if (!trimmed.value || !listId.value || props.busy) return
  emit('submit', {
    listId: listId.value,
    type: type.value.trim() || 'task',
    title: trimmed.value,
    ...(preview.value?.description ? { description: preview.value.description } : {}),
    ...(preview.value?.status ? { status: preview.value.status } : {}),
    ...(template.value?.checklists?.length
      ? { checklists: copyChecklists(template.value.checklists) }
      : {}),
  })
}
</script>

<template>
  <Modal
    :open="open"
    title="Nouvel élément"
    description="Ajoutez un élément en quelques secondes ; vous pourrez le compléter ensuite."
    @close="emit('close')"
  >
    <form class="space-y-4" @submit.prevent="submit">
      <label v-if="templateChoices.length" class="grid gap-1 text-sm">
        Modèle
        <SelectField
          :model-value="template?.id ?? ''"
          aria-label="Modèle"
          :options="[
            { value: '', label: 'Sans modèle' },
            ...templateChoices.map((entry) => ({
              value: entry.id,
              label: `${entry.name} (version ${entry.version})`,
            })),
          ]"
          @update:model-value="pickTemplate"
        />
      </label>
      <label class="grid gap-1 text-sm">
        Titre de l’élément
        <input
          v-model="title"
          autofocus
          required
          maxlength="200"
          class="h-10 rounded-md border border-line-input bg-surface px-3"
        />
      </label>
      <div class="grid gap-3 sm:grid-cols-2">
        <label class="grid min-w-0 gap-1 text-sm">
          Liste
          <SelectField
            v-model="listId"
            aria-label="Liste"
            :options="choices.map((list) => ({ value: list.id, label: list.name }))"
          />
        </label>
        <label class="grid min-w-0 gap-1 text-sm">
          Type
          <SelectField
            v-if="typeOptions.length"
            v-model="type"
            aria-label="Type"
            :options="typeOptions.map((option) => ({ value: option, label: option }))"
          />
          <input
            v-else
            v-model="type"
            required
            maxlength="60"
            class="h-10 min-w-0 rounded-md border border-line-input bg-surface px-3"
          />
        </label>
      </div>
      <section
        v-if="preview"
        aria-label="Aperçu du modèle"
        class="space-y-1 rounded-lg border border-dashed border-line-strong p-3 text-sm"
      >
        <p class="ds-caption text-fg-tertiary">Aperçu : ce que le modèle préremplit</p>
        <p class="break-words">
          Type <strong class="font-medium">{{ preview.type }}</strong>
          <template v-if="preview.status">
            · statut <strong class="font-medium">{{ preview.status }}</strong></template
          >
        </p>
        <p v-if="preview.statusIgnored" class="ds-caption break-words text-fg-warning">
          Le statut « {{ preview.statusIgnored }} » n’existe pas dans cette liste : le premier
          statut sera utilisé.
        </p>
        <p v-if="preview.description" class="ds-body-sm line-clamp-3 break-words text-fg-secondary">
          {{ preview.description }}
        </p>
        <ul v-if="preview.fields.length" class="ds-caption grid gap-0.5 text-fg-secondary">
          <li v-for="field in preview.fields" :key="field.name" class="break-words">
            Champ {{ field.name }} ·
            {{ field.present ? 'présent dans la liste' : 'absent de la liste (non créé)' }}
          </li>
        </ul>
      </section>
      <p v-if="!choices.length" role="status" class="text-sm text-muted-foreground">
        Créez d’abord une liste pour y ajouter des éléments.
      </p>
      <p v-if="error" role="alert" class="text-sm text-fg-danger">{{ error }}</p>
      <div class="flex justify-end gap-2">
        <Button variant="outline" @click="emit('close')">Annuler</Button>
        <Button type="submit" :disabled="busy || !trimmed || !listId">
          {{ busy ? 'Création…' : 'Créer' }}
        </Button>
      </div>
    </form>
  </Modal>
</template>
