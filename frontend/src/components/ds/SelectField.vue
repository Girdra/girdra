<script setup lang="ts">
import { computed } from 'vue'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { cn } from '@/lib/utils'
import { t } from '@/i18n'

defineOptions({ inheritAttrs: false })

export type SelectFieldOption = { value: string; label: string; disabled?: boolean }

/**
 * Dropdown list of the design system, instead of a native `<select>`: trigger, panel and options
 * follow the theme. The empty value (“All”, “Do not sync”) is an option like the others, while Reka
 * reserves the empty string for clearing: it goes through an internal value.
 */
const props = defineProps<{
  modelValue: string
  options: SelectFieldOption[]
  /** Text shown when no option matches the value. */
  placeholder?: string
  disabled?: boolean
  id?: string
  ariaLabel?: string
  class?: string
}>()
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()

const EMPTY = '__empty__'
const toInner = (value: string) => (value === '' ? EMPTY : value)

const selected = computed(() => props.options.find((option) => option.value === props.modelValue))
/** Label rendered by the component: Reka only knows it once the panel has been opened. */
const inner = computed(() => (selected.value ? toInner(props.modelValue) : ''))

function update(value: unknown) {
  const next = typeof value === 'string' && value !== EMPTY ? value : ''
  if (next !== props.modelValue) emit('update:modelValue', next)
}
</script>

<template>
  <Select :model-value="inner" :disabled="disabled ?? false" @update:model-value="update">
    <SelectTrigger
      v-bind="$attrs"
      :id="id"
      :aria-label="ariaLabel"
      @click.stop
      :class="
        cn(
          'ds-body-sm h-10 w-full min-w-0 rounded-lg border-line-input bg-surface px-3 text-left hover:bg-hover focus-visible:shadow-focus md:h-9',
          props.class,
        )
      "
    >
      <SelectValue class="truncate">
        <span v-if="selected" class="truncate">{{ selected.label }}</span>
        <span v-else class="truncate text-muted-foreground">{{
          placeholder ?? t('common.choose')
        }}</span>
      </SelectValue>
    </SelectTrigger>
    <SelectContent class="max-h-72">
      <SelectItem
        v-for="option in options"
        :key="option.value"
        :value="toInner(option.value)"
        :data-option-value="option.value"
        :disabled="option.disabled ?? false"
      >
        {{ option.label }}
      </SelectItem>
    </SelectContent>
  </Select>
</template>
