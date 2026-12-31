<script setup lang="ts">
import { computed } from 'vue'
import InlineText from '@/components/views/lists/InlineText.vue'
import DateField from '@/components/views/lists/DateField.vue'
import FieldRelation from '@/components/views/lists/FieldRelation.vue'
import FieldOptions from '@/components/views/lists/FieldOptions.vue'
import SelectField from '@/components/ds/SelectField.vue'
import PriorityFlag from '@/components/ds/PriorityFlag.vue'
import { PRIORITY_PROVENANCE, priorityLevel } from '@/lib/priority'
import type { CustomValue, OrganizationField } from '@/lib/api'
import { fieldDisplay, fieldDraft, fieldValueFrom } from '@/lib/customFields'
import { relationPath } from '@/lib/sourceLinks'
import { t } from '@/i18n'

const props = defineProps<{
  field: OrganizationField
  value: CustomValue | undefined
  /** Name of the item, to label the control for screen readers. */
  itemLabel: string
  readonly?: boolean
  id?: string
}>()
const emit = defineEmits<{ change: [value: CustomValue | null]; invalid: [message: string] }>()

const label = computed(() => t('field.ofItem', { field: props.field.name, item: props.itemLabel }))
const relationHref = computed(() =>
  props.value?.relation ? relationPath(props.value.relation) : undefined,
)

const pullRequestHref = computed(() => {
  if (props.field.type !== 'pull-request' || !props.value?.text) return undefined
  try {
    const url = new URL(props.value.text)
    return url.protocol === 'https:' &&
      url.hostname === 'github.com' &&
      /^\/[^/]+\/[^/]+\/pull\/\d+\/?$/.test(url.pathname)
      ? url.href
      : undefined
  } catch {
    return undefined
  }
})

const selectOptions = computed(() => [
  { value: '', label: '—' },
  ...(props.field.options ?? []).map((option) => ({ value: option, label: option })),
])

function commit(raw: string | boolean) {
  const next = fieldValueFrom(props.field, raw)
  if (next === undefined) {
    emit('invalid', t('field.invalid', { name: props.field.name }))
    return
  }
  emit('change', next)
}
</script>

<template>
  <span v-if="field.type === 'checkbox'" data-no-drag>
    <input
      :id="id"
      type="checkbox"
      :checked="value?.checkbox === true"
      :disabled="readonly"
      :aria-label="label"
      @click.stop
      @change="commit(($event.target as HTMLInputElement).checked)"
    />
  </span>
  <FieldRelation
    v-else-if="field.type === 'relation' && !readonly"
    :value="value"
    :id="id"
    :label="label"
    @change="emit('change', $event)"
  />
  <span v-else-if="field.type === 'relation'" class="inline-flex max-w-full items-center gap-1">
    <RouterLink
      v-if="
        relationHref && value?.relation?.available !== false && value?.relation?.archived !== true
      "
      :to="relationHref"
      class="truncate text-primary underline-offset-2 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      :title="value?.relation?.label ?? value?.relation?.id"
      >{{ fieldDisplay(value) || '—' }}</RouterLink
    >
    <span v-else class="truncate" :title="fieldDisplay(value) || '—'">
      {{ fieldDisplay(value) || '—' }}
    </span>
    <span
      v-if="value?.relation?.available === false || value?.relation?.archived === true"
      class="text-muted-foreground"
    >
      ({{
        value?.relation?.archived === true
          ? t('field.relationArchived')
          : t('field.relationUnavailable')
      }})
    </span>
  </span>
  <div
    v-else-if="field.type === 'select' && field.provenance === PRIORITY_PROVENANCE"
    class="flex min-w-0 flex-wrap items-center gap-1"
    data-no-drag
  >
    <PriorityFlag
      v-if="value?.option"
      :label="value.option"
      :level="priorityLevel(field.options, value.option)"
    />
    <SelectField
      :id="id"
      :model-value="value?.option ?? ''"
      :options="selectOptions"
      :aria-label="label"
      :disabled="readonly"
      class="h-8 w-auto rounded-md border-transparent bg-transparent px-2 text-fg-secondary hover:border-line-input hover:bg-hover"
      data-no-drag
      @click.stop
      @update:model-value="commit"
    />
  </div>
  <SelectField
    v-else-if="field.type === 'select'"
    :id="id"
    :model-value="value?.option ?? ''"
    :options="selectOptions"
    :aria-label="label"
    :disabled="readonly"
    class="h-8 w-auto rounded-md border-transparent bg-transparent px-2 text-fg-secondary hover:border-line-input hover:bg-hover"
    data-no-drag
    @click.stop
    @update:model-value="commit"
  />
  <FieldOptions
    v-else-if="field.type === 'tags' || field.type === 'multi-select'"
    :id="id"
    :options="field.options ?? []"
    :selected="value?.options ?? []"
    :label="label"
    :readonly="readonly"
    @change="commit($event.join('\n'))"
  />
  <DateField
    v-else-if="field.type === 'date'"
    :input-id="id"
    :model-value="fieldDraft(value)"
    :label="label"
    :disabled="readonly"
    data-no-drag
    class="ds-body-sm rounded-md border border-transparent px-2 py-1 hover:border-line-input hover:bg-hover"
    @click.stop
    @change="commit"
    @invalid="emit('invalid', t('field.invalid', { name: field.name }))"
  />
  <div v-else class="flex min-w-0 flex-wrap items-center gap-1">
    <InlineText
      :id="id"
      :model-value="fieldDraft(value)"
      :label="label"
      :readonly="readonly"
      :input-mode="field.type === 'number' || field.type === 'amount' ? 'decimal' : 'text'"
      :placeholder="field.type === 'amount' ? t('field.amountInEuros') : t('field.enterValue')"
      allow-empty
      @save="commit"
    >
      <span :class="!fieldDisplay(value) && 'text-muted-foreground'">{{
        fieldDisplay(value) || '—'
      }}</span>
    </InlineText>
    <a
      v-if="pullRequestHref"
      :href="pullRequestHref"
      target="_blank"
      rel="noopener noreferrer"
      class="ds-caption rounded-md px-1.5 py-1 text-fg-brand hover:bg-hover hover:underline"
      :aria-label="t('field.openPullRequest')"
      @click.stop
      >{{ t('field.openExternal') }}</a
    >
  </div>
</template>
