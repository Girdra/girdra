<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import { X } from '@/components/icons'
import { fold } from '@/lib/search'
import { t } from '@/i18n'

export type MultiPickerOption = { value: string; label: string; hint?: string }

/**
 * Choice of several values among many: a search field, a scrollable list of check boxes, the number
 * selected, and the selection as removable chips. Nothing selected means “all” for the caller.
 */
const props = defineProps<{
  label: string
  options: MultiPickerOption[]
  /** Text when nothing is selected. */
  emptyHint: string
  /** Text when the list of options is empty. */
  noOptions: string
  /** Chips shown before “+N”. */
  maxChips?: number
}>()
const selected = defineModel<string[]>({ required: true })

const id = useId()
const query = ref('')
const shown = computed(() => {
  const wanted = fold(query.value.trim())
  return wanted
    ? props.options.filter((option) =>
        fold(`${option.label} ${option.hint ?? ''}`).includes(wanted),
      )
    : props.options
})
const labelOf = (value: string) =>
  props.options.find((option) => option.value === value)?.label ?? value
const chips = computed(() => selected.value.slice(0, props.maxChips ?? 6))
const more = computed(() => selected.value.length - chips.value.length)

function toggle(value: string, on: boolean) {
  selected.value = on
    ? [...selected.value, value]
    : selected.value.filter((entry) => entry !== value)
}
function selectShown() {
  const current = new Set(selected.value)
  selected.value = [
    ...selected.value,
    ...shown.value.map((o) => o.value).filter((v) => !current.has(v)),
  ]
}
function clearShown() {
  const hidden = new Set(shown.value.map((option) => option.value))
  selected.value = selected.value.filter((value) => !hidden.has(value))
}
</script>

<template>
  <div class="grid gap-2" role="group" :aria-labelledby="`${id}-label`">
    <div class="flex items-baseline justify-between gap-2">
      <span :id="`${id}-label`" class="ds-body-sm-strong">{{ label }}</span>
      <span class="ds-caption text-muted-foreground" aria-live="polite">{{
        selected.length ? t('picker.selected', { count: selected.length }) : emptyHint
      }}</span>
    </div>
    <ul v-if="selected.length" class="flex flex-wrap gap-1" :aria-label="t('picker.selection')">
      <li v-for="value in chips" :key="value">
        <button
          type="button"
          class="ds-caption inline-flex h-6 max-w-40 items-center gap-1 rounded-full bg-tag-slate pr-1.5 pl-2.5 text-tag-slate-fg hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
          :aria-label="t('picker.remove', { name: labelOf(value) })"
          @click="toggle(value, false)"
        >
          <span class="truncate">{{ labelOf(value) }}</span>
          <X class="size-3 shrink-0" aria-hidden="true" />
        </button>
      </li>
      <li v-if="more > 0" class="ds-caption self-center text-muted-foreground">+{{ more }}</li>
    </ul>
    <div v-if="options.length" class="grid gap-1 rounded-lg border border-line-subtle p-2">
      <div class="flex flex-wrap items-center gap-1">
        <input
          v-model="query"
          type="search"
          class="input h-8 min-w-0 flex-1 basis-32"
          :aria-label="t('picker.search', { name: label })"
          :placeholder="t('picker.searchPlaceholder')"
        />
        <button
          type="button"
          class="ds-caption h-8 rounded-md px-2 hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
          :disabled="!shown.length"
          @click="selectShown"
        >
          {{ query ? t('picker.selectShown') : t('picker.selectAll') }}
        </button>
        <button
          type="button"
          class="ds-caption h-8 rounded-md px-2 hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
          :disabled="!selected.length"
          @click="clearShown"
        >
          {{ query ? t('picker.clearShown') : t('picker.clear') }}
        </button>
      </div>
      <ul class="max-h-56 overflow-y-auto">
        <li v-for="option in shown" :key="option.value">
          <label
            class="ds-body-sm flex min-h-8 cursor-pointer items-center gap-2 rounded-md px-2 hover:bg-hover"
          >
            <input
              type="checkbox"
              :checked="selected.includes(option.value)"
              @change="toggle(option.value, ($event.target as HTMLInputElement).checked)"
            />
            <span class="min-w-0 flex-1 truncate" :title="option.label">{{ option.label }}</span>
            <span v-if="option.hint" class="ds-caption shrink-0 text-muted-foreground">{{
              option.hint
            }}</span>
          </label>
        </li>
        <li v-if="!shown.length" class="ds-caption px-2 py-3 text-muted-foreground">
          {{ t('picker.noMatch') }}
        </li>
      </ul>
    </div>
    <p v-else class="ds-caption text-muted-foreground">{{ noOptions }}</p>
  </div>
</template>
