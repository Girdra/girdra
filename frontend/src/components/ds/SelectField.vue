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

defineOptions({ inheritAttrs: false })

export type SelectFieldOption = { value: string; label: string; disabled?: boolean }

/**
 * Liste déroulante du design system, à la place d'un `<select>` natif : déclencheur, panneau et
 * options suivent le thème. La valeur vide (« Tous », « Ne pas synchroniser ») est une option comme
 * les autres, alors que Reka réserve la chaîne vide à l'effacement : elle passe par une valeur interne.
 */
const props = defineProps<{
  modelValue: string
  options: SelectFieldOption[]
  /** Texte affiché quand aucune option ne correspond à la valeur. */
  placeholder?: string
  disabled?: boolean
  id?: string
  ariaLabel?: string
  class?: string
}>()
const emit = defineEmits<{ 'update:modelValue': [value: string] }>()

const EMPTY = '__vide__'
const toInner = (value: string) => (value === '' ? EMPTY : value)

const selected = computed(() => props.options.find((option) => option.value === props.modelValue))
/** Libellé rendu par le composant : Reka ne le connaît qu'une fois le panneau ouvert. */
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
        <span v-else class="truncate text-muted-foreground">{{ placeholder ?? 'Choisir' }}</span>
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
