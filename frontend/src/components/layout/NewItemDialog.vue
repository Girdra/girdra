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
import { useTaskTypes } from '@/composables/useTaskTypes'
import { t } from '@/i18n'

/**
 * Quick creation of an item: title, list and type. Projection lists (without statuses, mirrors of a
 * business resource) do not receive items created here.
 */
const props = defineProps<{
  open: boolean
  lists: OrganizationList[]
  listId?: string
  type?: string
  /** Configured types on offer; without them, the type is free text. */
  types?: string[]
  /**
   * Templates on offer: they fill in type, title, description and status, and everything can still
   * be changed.
   */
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
      /** Values from a template: description and status (already known to the list). */
      description?: string
      status?: string
      /** Checklists of the template, unchecked and without ids. */
      checklists?: Checklist[]
    },
  ]
}>()

const { labelOf } = useTaskTypes()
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
// the fields of the target list tell which fields of the template already exist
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
    :title="t('nav.newItem.title')"
    :description="t('newItem.hint')"
    @close="emit('close')"
  >
    <form class="space-y-4" @submit.prevent="submit">
      <label v-if="templateChoices.length" class="grid gap-1 text-sm">
        {{ t('newItem.template') }}
        <SelectField
          :model-value="template?.id ?? ''"
          :aria-label="t('newItem.template')"
          :options="[
            { value: '', label: t('newItem.noTemplate') },
            ...templateChoices.map((entry) => ({
              value: entry.id,
              label: t('newItem.templateVersion', { name: entry.name, version: entry.version }),
            })),
          ]"
          @update:model-value="pickTemplate"
        />
      </label>
      <label class="grid gap-1 text-sm">
        {{ t('newItem.itemTitle') }}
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
          {{ t('common.list') }}
          <SelectField
            v-model="listId"
            :aria-label="t('common.list')"
            :options="choices.map((list) => ({ value: list.id, label: list.name }))"
          />
        </label>
        <label class="grid min-w-0 gap-1 text-sm">
          {{ t('common.type') }}
          <SelectField
            v-if="typeOptions.length"
            v-model="type"
            :aria-label="t('common.type')"
            :options="typeOptions.map((option) => ({ value: option, label: labelOf(option) }))"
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
        :aria-label="t('newItem.preview')"
        class="space-y-1 rounded-lg border border-dashed border-line-strong p-3 text-sm"
      >
        <p class="ds-caption text-fg-tertiary">{{ t('newItem.previewHint') }}</p>
        <p class="break-words">
          {{ t('common.type') }} <strong class="font-medium">{{ labelOf(preview.type) }}</strong>
          <template v-if="preview.status">
            {{ t('newItem.previewStatus') }}
            <strong class="font-medium">{{ preview.status }}</strong></template
          >
        </p>
        <p v-if="preview.statusIgnored" class="ds-caption break-words text-fg-warning">
          {{ t('newItem.statusIgnored', { status: preview.statusIgnored }) }}
        </p>
        <p v-if="preview.description" class="ds-body-sm line-clamp-3 break-words text-fg-secondary">
          {{ preview.description }}
        </p>
        <ul v-if="preview.fields.length" class="ds-caption grid gap-0.5 text-fg-secondary">
          <li v-for="field in preview.fields" :key="field.name" class="break-words">
            {{
              t('newItem.previewField', {
                name: field.name,
                state: field.present ? t('newItem.fieldPresent') : t('newItem.fieldMissing'),
              })
            }}
          </li>
        </ul>
      </section>
      <p v-if="!choices.length" role="status" class="text-sm text-muted-foreground">
        {{ t('newItem.noList') }}
      </p>
      <p v-if="error" role="alert" class="text-sm text-fg-danger">{{ error }}</p>
      <div class="flex justify-end gap-2">
        <Button variant="outline" @click="emit('close')">{{ t('common.cancel') }}</Button>
        <Button type="submit" :disabled="busy || !trimmed || !listId">
          {{ busy ? t('common.creating') : t('common.create') }}
        </Button>
      </div>
    </form>
  </Modal>
</template>
