<script setup lang="ts">
import SelectField from '@/components/ds/SelectField.vue'
import { ref, watch } from 'vue'
import { api, type RelationChoice } from '@/lib/api'
import type { CustomValue } from '@/lib/api'
import { relationPath } from '@/lib/sourceLinks'
import { computed } from 'vue'
import { t } from '@/i18n'

const props = defineProps<{
  value: CustomValue | undefined
  label: string
  inputId?: string
  readonly?: boolean
}>()
const emit = defineEmits<{ change: [value: CustomValue | null] }>()
const domains: Array<{ id: RelationChoice['domain']; label: string }> = [
  { id: 'item', label: t('common.items') },
]
const selectableDomains = domains.map((entry) => entry.id as string)
const initialDomain = props.value?.relation?.domain
const domain = ref(initialDomain || 'item')
const unsupportedCurrentDomain = computed(() =>
  props.value?.relation && !selectableDomains.includes(props.value.relation.domain)
    ? props.value.relation.domain
    : '',
)
const search = ref('')
const choices = ref<RelationChoice[]>([])
const loading = ref(false)
const error = ref('')
let requestNumber = 0

watch([domain, search], async ([selectedDomain, text]) => {
  const current = ++requestNumber
  choices.value = []
  if (text.trim().length < 2) return
  loading.value = true
  error.value = ''
  try {
    if (!selectableDomains.includes(selectedDomain)) return
    const result = await api.listRelationChoices(
      selectedDomain as RelationChoice['domain'],
      text.trim(),
    )
    if (current === requestNumber) choices.value = result
  } catch {
    if (current === requestNumber) error.value = t('relation.loadFailed')
  } finally {
    if (current === requestNumber) loading.value = false
  }
})

function select(choice: RelationChoice) {
  emit('change', {
    type: 'relation',
    relation: {
      domain: choice.domain,
      id: choice.id,
      label: choice.label,
      available: choice.available,
      archived: choice.archived,
    },
  })
}
</script>

<template>
  <div data-no-drag class="min-w-48 space-y-1">
    <div class="flex items-center gap-1">
      <SelectField
        v-model="domain"
        :aria-label="t('relation.domainOf', { name: label })"
        :disabled="readonly"
        class="h-7 w-auto max-w-32 px-1 text-xs"
        :options="[
          ...(unsupportedCurrentDomain
            ? [{ value: domain, label: t('relation.legacyDomain'), disabled: true }]
            : []),
          ...domains.map((entry) => ({ value: entry.id, label: entry.label })),
        ]"
      />
      <input
        :id="inputId"
        v-model="search"
        type="search"
        :aria-label="t('relation.searchIn', { name: label })"
        :placeholder="t('relation.searchPlaceholder')"
        :disabled="readonly"
        class="min-w-0 rounded border border-line-input bg-surface px-2 py-1 text-xs"
      />
      <button
        v-if="value?.relation"
        type="button"
        :disabled="readonly"
        class="rounded px-1 text-xs underline disabled:opacity-50"
        :aria-label="t('common.clearNamed', { name: label })"
        @click="emit('change', null)"
      >
        {{ t('common.clear') }}
      </button>
    </div>
    <a
      v-if="value?.relation"
      :href="relationPath(value.relation)"
      class="block truncate text-xs underline"
    >
      {{ value.relation.label || value.relation.id }}
      <span v-if="value.relation.archived">{{ t('relation.archivedSuffix') }}</span>
      <span v-else-if="value.relation.available === false">{{
        t('relation.unavailableSuffix')
      }}</span>
    </a>
    <p v-if="unsupportedCurrentDomain" class="text-xs text-muted-foreground">
      {{ t('relation.legacyHint') }}
    </p>
    <p v-if="loading" role="status" class="text-xs">{{ t('relation.searching') }}</p>
    <p v-else-if="error" role="alert" class="text-xs">{{ error }}</p>
    <p v-else-if="search.trim().length < 2" class="text-xs text-muted-foreground">
      {{ t('relation.minCharacters') }}
    </p>
    <div
      v-else
      role="listbox"
      :aria-label="t('relation.resultsFor', { name: label })"
      class="max-h-36 overflow-auto"
    >
      <button
        v-for="choice in choices"
        :key="choice.id"
        type="button"
        role="option"
        :aria-selected="choice.id === value?.relation?.id"
        class="block w-full truncate rounded px-2 py-1 text-left text-xs hover:bg-muted focus-visible:ring-2"
        @click="select(choice)"
      >
        {{ choice.label }}
      </button>
      <p v-if="!choices.length" class="px-2 py-1 text-xs text-muted-foreground">
        {{ t('relation.noResults') }}
      </p>
    </div>
  </div>
</template>
