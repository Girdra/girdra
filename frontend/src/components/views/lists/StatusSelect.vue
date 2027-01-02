<script setup lang="ts">
import { computed } from 'vue'
import SelectField from '@/components/ds/SelectField.vue'
import StatusIcon from '@/components/ds/StatusIcon.vue'
import type { ListStatus } from '@/lib/api'
import { statusKind } from '@/lib/statusKind'
import { SOFT_TONE, toneOf } from '@/lib/tones'
import { cn } from '@/lib/utils'
import { t } from '@/i18n'

const props = defineProps<{
  modelValue: string
  statuses: ListStatus[]
  label: string
  disabled?: boolean
}>()
const emit = defineEmits<{ change: [status: string] }>()

/** A status that only the item carries (legacy text) stays selectable so it is not silently replaced. */
const options = computed(() => {
  const names = props.statuses.map((status) => status.name)
  return props.modelValue && !names.includes(props.modelValue)
    ? [...names, props.modelValue]
    : names
})
const current = computed(() => props.statuses.find((s) => s.name === props.modelValue))
const tone = computed(() => toneOf(current.value?.color) ?? 'slate')
const kind = computed(() => statusKind(props.statuses, props.modelValue))
</script>

<template>
  <!-- Status pill: status color, capitals, shape of the status on the left. -->
  <span
    :title="modelValue || undefined"
    :class="
      cn(
        'relative inline-flex h-6 max-w-full items-center gap-1.5 rounded-md pr-1.5 pl-1.5 text-[0.6875rem] font-semibold tracking-wide uppercase',
        SOFT_TONE[tone],
      )
    "
  >
    <StatusIcon :kind="kind" :tone="tone" class="size-3.5" decorative />
    <SelectField
      :model-value="modelValue"
      :options="[
        ...(!modelValue ? [{ value: '', label: t('status.none'), disabled: true }] : []),
        ...options.map((name) => ({ value: name, label: name })),
      ]"
      :aria-label="label"
      :disabled="disabled || !statuses.length"
      class="h-6 w-auto gap-1 border-transparent bg-transparent px-0.5 py-0 text-[0.6875rem] font-semibold tracking-wide uppercase shadow-none data-[size=default]:h-6 md:h-6 dark:bg-transparent hover:bg-transparent dark:hover:bg-transparent"
      data-no-drag
      @click.stop
      @update:model-value="emit('change', $event)"
    />
  </span>
</template>
