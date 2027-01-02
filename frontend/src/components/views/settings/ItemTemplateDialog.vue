<script setup lang="ts">
import SelectField from '@/components/ds/SelectField.vue'
import { computed, ref, watch } from 'vue'
import { Plus, Trash2 } from '@/components/icons'
import Button from '@/components/ui/Button.vue'
import Modal from '@/components/ui/Modal.vue'
import ItemChecklists from '@/components/views/lists/ItemChecklists.vue'
import type { Checklist, ItemTemplate, ItemTemplateField, ItemTemplateInput } from '@/lib/api'
import { FIELD_TYPES } from '@/lib/customFields'
import { provenanceLabel } from '@/lib/itemTemplates'
import { useTaskTypes } from '@/composables/useTaskTypes'
import { t } from '@/i18n'

/**
 * Creation or change of an item template: type, description, suggested status and field
 * definitions. Each save creates a new version; items already created do not change.
 */
const props = defineProps<{
  open: boolean
  template: ItemTemplate | null
  /** Types on offer (names); without them, the type is free text. */
  types: string[]
  busy?: boolean
  error?: string
}>()
const emit = defineEmits<{ close: []; submit: [input: ItemTemplateInput] }>()

type Row = { key: number; name: string; type: string; options: string }
let nextKey = 0
const name = ref('')
const { labelOf } = useTaskTypes()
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
    :title="template ? t('itemTemplate.edit', { name: template.name }) : t('itemTemplate.new')"
    :description="t('itemTemplate.hint')"
    @close="emit('close')"
  >
    <form class="space-y-4" @submit.prevent="submit">
      <p
        v-if="template"
        class="ds-caption rounded-md bg-subtle px-3 py-2 break-words text-fg-secondary"
      >
        {{
          t('itemTemplate.versionHint', {
            version: template.version,
            origin: provenanceLabel(template),
            next: template.version + 1,
          })
        }}
      </p>
      <label class="grid gap-1 text-sm">
        {{ t('view.template.name') }}
        <input v-model="name" autofocus required maxlength="120" :class="input" />
      </label>
      <div class="grid gap-3 sm:grid-cols-2">
        <label class="grid min-w-0 gap-1 text-sm">
          {{ t('common.type') }}
          <SelectField
            v-if="typeOptions.length"
            v-model="itemType"
            :aria-label="t('item.type')"
            :options="typeOptions.map((option) => ({ value: option, label: labelOf(option) }))"
          />
          <input v-else v-model="itemType" required maxlength="60" :class="input" />
        </label>
        <label class="grid min-w-0 gap-1 text-sm">
          {{ t('itemTemplate.suggestedStatus') }}
          <input
            v-model="defaultStatus"
            maxlength="60"
            :placeholder="t('itemTemplate.firstStatus')"
            :class="input"
          />
        </label>
      </div>
      <label class="grid gap-1 text-sm">
        {{ t('common.description') }}
        <textarea
          v-model="description"
          rows="3"
          maxlength="2000"
          class="w-full rounded-md border border-line-input bg-surface px-3 py-2"
        />
      </label>

      <fieldset class="grid gap-2 rounded-lg border border-line-subtle p-3">
        <legend class="px-1 text-sm">{{ t('itemTemplate.suggestedRecurrence') }}</legend>
        <p class="ds-caption text-fg-tertiary">
          {{ t('itemTemplate.recurrenceHint') }}
        </p>
        <div class="grid gap-3 sm:grid-cols-2">
          <label class="grid gap-1 text-sm">
            {{ t('itemTemplate.frequency') }}
            <SelectField
              v-model="recurrenceFrequency"
              :class="input"
              :options="[
                { value: '', label: t('common.noneOption') },
                { value: 'daily', label: t('itemTemplate.daily') },
                { value: 'weekly', label: t('itemTemplate.weekly') },
                { value: 'monthly', label: t('itemTemplate.monthly') },
                { value: 'yearly', label: t('itemTemplate.yearly') },
              ]"
            />
          </label>
          <label v-if="recurrenceFrequency" class="grid gap-1 text-sm">
            {{ t('recurrenceDialog.interval') }}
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
        <legend class="mb-1 text-sm">{{ t('itemTemplate.expectedFields') }}</legend>
        <p v-if="!rows.length" class="ds-caption text-fg-tertiary">
          {{ t('itemTemplate.noFields') }}
        </p>
        <div
          v-for="(row, index) in rows"
          :key="row.key"
          class="grid min-w-0 grid-cols-[minmax(0,1fr)_auto] gap-2 rounded-lg border border-line-subtle p-2 sm:grid-cols-[minmax(0,1fr)_9rem_auto]"
        >
          <input
            v-model="row.name"
            maxlength="60"
            :aria-label="t('itemTemplate.fieldName', { number: index + 1 })"
            :placeholder="t('field.name')"
            :class="input"
          />
          <SelectField
            v-model="row.type"
            :aria-label="t('itemTemplate.fieldType', { number: index + 1 })"
            class="max-sm:col-span-2 max-sm:row-start-2"
            :options="FIELD_TYPES.map((entry) => ({ value: entry.type, label: entry.label }))"
          />
          <Button
            variant="ghost"
            size="icon"
            class="size-10"
            :aria-label="t('itemTemplate.removeField', { name: row.name || index + 1 })"
            @click="rows = rows.filter((entry) => entry.key !== row.key)"
          >
            <Trash2 class="size-4" aria-hidden="true" />
          </Button>
          <input
            v-if="withChoices(row.type)"
            v-model="row.options"
            :aria-label="t('itemTemplate.fieldOptions', { number: index + 1 })"
            :placeholder="t('itemTemplate.optionsPlaceholder')"
            :class="[input, 'col-span-full']"
          />
        </div>
        <Button
          variant="outline"
          size="sm"
          class="justify-self-start"
          @click="rows = [...rows, rowOf()]"
        >
          <Plus class="size-3.5" aria-hidden="true" />{{ t('field.add') }}
        </Button>
      </fieldset>

      <p v-if="error" role="alert" class="text-sm break-words text-fg-danger">{{ error }}</p>
      <div class="flex justify-end gap-2">
        <Button variant="outline" @click="emit('close')">{{ t('common.cancel') }}</Button>
        <Button type="submit" :disabled="busy || !trimmed">
          {{ busy ? t('common.saving') : template ? t('common.save') : t('itemTemplate.create') }}
        </Button>
      </div>
    </form>
  </Modal>
</template>
