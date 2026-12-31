<script setup lang="ts">
import { computed, ref } from 'vue'
import Button from '@/components/ui/Button.vue'
import FieldDialog from '@/components/views/lists/FieldDialog.vue'
import type { FieldInput, OrganizationField } from '@/lib/api'
import { api, ApiError } from '@/lib/api'
import { fieldTypeLabel, liveFields } from '@/lib/customFields'

const props = defineProps<{
  listId: string
  fields: OrganizationField[]
  readonly?: boolean
}>()
const emit = defineEmits<{ 'update:fields': [fields: OrganizationField[]] }>()

const dialogOpen = ref(false)
const editing = ref<OrganizationField | null>(null)
const busy = ref(false)
const error = ref('')
const notice = ref('')

const ordered = computed(() =>
  [...props.fields].sort(
    (a, b) => (a.archivedAt ? 1 : 0) - (b.archivedAt ? 1 : 0) || (a.order ?? 0) - (b.order ?? 0),
  ),
)
const active = computed(() => liveFields(props.fields))
const archived = computed(() => props.fields.filter((field) => field.archivedAt))

function openCreate() {
  editing.value = null
  error.value = ''
  notice.value = ''
  dialogOpen.value = true
}
function openEdit(field: OrganizationField) {
  editing.value = field
  error.value = ''
  notice.value = ''
  dialogOpen.value = true
}
function replace(field: OrganizationField) {
  emit(
    'update:fields',
    props.fields.some((entry) => entry.id === field.id)
      ? props.fields.map((entry) => (entry.id === field.id ? field : entry))
      : [...props.fields, field],
  )
}
async function submit(input: FieldInput) {
  busy.value = true
  error.value = ''
  try {
    const saved = editing.value
      ? await api.saveOrganizationField(editing.value, input)
      : await api.createOrganizationField(props.listId, {
          ...input,
          order: active.value.length + 1,
        })
    replace(saved)
    dialogOpen.value = false
    notice.value = editing.value ? 'Champ modifié.' : 'Champ ajouté.'
  } catch (cause) {
    error.value = cause instanceof ApiError ? cause.message : 'Impossible d’enregistrer le champ.'
  } finally {
    busy.value = false
  }
}
async function setArchived(field: OrganizationField, restore: boolean) {
  busy.value = true
  error.value = ''
  try {
    replace(
      restore
        ? await api.restoreOrganizationField(field)
        : await api.archiveOrganizationField(field),
    )
    notice.value = restore ? 'Champ restauré.' : 'Champ archivé.'
  } catch (cause) {
    error.value = cause instanceof ApiError ? cause.message : 'Impossible de modifier le champ.'
  } finally {
    busy.value = false
  }
}
async function move(field: OrganizationField, delta: -1 | 1) {
  const index = active.value.findIndex((entry) => entry.id === field.id)
  const other = active.value[index + delta]
  if (!other) return
  busy.value = true
  error.value = ''
  try {
    const updated = await api.saveOrganizationField(field, {
      order: other.order ?? index + delta + 1,
    })
    const swapped = await api.saveOrganizationField(other, { order: field.order ?? index + 1 })
    replace(updated)
    replace(swapped)
    notice.value = 'Ordre des champs enregistré.'
  } catch (cause) {
    error.value = cause instanceof ApiError ? cause.message : 'Impossible de déplacer le champ.'
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <section class="space-y-3" aria-labelledby="fields-manager-title">
    <div class="flex flex-wrap items-start justify-between gap-3">
      <div>
        <h3 id="fields-manager-title" class="font-semibold">Champs personnalisés</h3>
        <p class="mt-1 text-sm text-muted-foreground">
          Définissez les données propres à cette liste. L’ordre est repris dans les vues et la fiche
          d’un élément.
        </p>
      </div>
      <Button v-if="!readonly" size="sm" @click="openCreate">Nouveau champ</Button>
    </div>
    <p v-if="notice" role="status" class="text-sm text-muted-foreground">{{ notice }}</p>
    <p v-if="error" role="alert" class="text-sm text-destructive">{{ error }}</p>
    <ul v-if="ordered.length" class="grid gap-2">
      <li
        v-for="field in ordered"
        :key="field.id"
        class="flex flex-col gap-2 rounded-lg border border-line-subtle p-3 sm:flex-row sm:items-center"
      >
        <div class="min-w-0 flex-1">
          <p class="truncate font-medium" :title="field.name">{{ field.name }}</p>
          <p class="text-sm text-muted-foreground">
            {{ fieldTypeLabel(field.type) }}
            <template v-if="field.options?.length"> · {{ field.options.join(', ') }}</template>
            <template v-if="field.archivedAt"> · Archivé</template>
          </p>
        </div>
        <div v-if="!readonly" class="flex flex-wrap gap-1">
          <Button
            v-if="
              !field.archivedAt && field.type !== 'tags' && field.provenance !== 'standard:priority'
            "
            variant="ghost"
            size="sm"
            :disabled="busy || active[0]?.id === field.id"
            :aria-label="`Monter le champ ${field.name}`"
            @click="move(field, -1)"
          >
            ↑
          </Button>
          <Button
            v-if="
              !field.archivedAt && field.type !== 'tags' && field.provenance !== 'standard:priority'
            "
            variant="ghost"
            size="sm"
            :disabled="busy || active[active.length - 1]?.id === field.id"
            :aria-label="`Descendre le champ ${field.name}`"
            @click="move(field, 1)"
          >
            ↓
          </Button>
          <Button
            v-if="!field.archivedAt && field.provenance !== 'standard:priority'"
            variant="outline"
            size="sm"
            :disabled="busy"
            @click="openEdit(field)"
          >
            Modifier
          </Button>
          <Button
            v-if="field.type !== 'tags' && field.provenance !== 'standard:priority'"
            variant="outline"
            size="sm"
            :disabled="busy"
            @click="setArchived(field, Boolean(field.archivedAt))"
          >
            {{ field.archivedAt ? 'Restaurer' : 'Archiver' }}
          </Button>
        </div>
      </li>
    </ul>
    <p v-else class="rounded-lg border border-dashed p-3 text-sm text-muted-foreground">
      Aucun champ personnalisé.
    </p>
    <p v-if="archived.length && readonly" class="text-sm text-muted-foreground">
      {{ archived.length }} champ{{ archived.length > 1 ? 's' : '' }} archivé{{
        archived.length > 1 ? 's' : ''
      }}.
    </p>
    <FieldDialog
      :open="dialogOpen"
      :field="editing"
      :busy="busy"
      :error="error"
      @close="dialogOpen = false"
      @submit="submit"
    />
  </section>
</template>
