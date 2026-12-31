<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import { t } from '@/i18n'

const props = defineProps<{
  modelValue: string
  id?: string
  inputMode?: 'text' | 'decimal'
  placeholder?: string
  label: string
  readonly?: boolean
  /** Lets the person clear the value (optional fields); titles cannot be empty. */
  allowEmpty?: boolean
  /** Starts editing when the value becomes true (renaming from the actions menu). */
  start?: boolean
}>()
const emit = defineEmits<{ save: [value: string]; done: [] }>()

const editing = ref(false)
const draft = ref('')
const input = ref<HTMLInputElement>()
let done = false

async function begin() {
  if (props.readonly) return
  draft.value = props.modelValue
  done = false
  editing.value = true
  await nextTick()
  input.value?.focus()
  input.value?.select()
}
watch(
  () => props.start,
  (start) => {
    if (start) void begin()
  },
  { immediate: true },
)
function finish(save: boolean) {
  if (done) return
  done = true
  editing.value = false
  emit('done')
  if (!save) return
  const next = draft.value.trim()
  if ((next || props.allowEmpty) && next !== props.modelValue) emit('save', next)
}
</script>

<template>
  <input
    v-if="editing"
    :id="id"
    ref="input"
    v-model="draft"
    :aria-label="label"
    :inputmode="inputMode"
    :placeholder="placeholder"
    data-no-drag
    class="ds-body-sm w-full min-w-0 rounded-md border border-line-focus bg-background px-2 py-1 focus-visible:shadow-focus focus-visible:outline-none"
    @click.stop
    @keydown.enter.prevent="finish(true)"
    @keydown.esc.stop.prevent="finish(false)"
    @blur="finish(true)"
  />
  <span v-else-if="readonly"
    ><slot>{{ modelValue }}</slot></span
  >
  <span
    v-else
    :id="id"
    role="button"
    tabindex="0"
    :aria-label="t('common.editValue', { label, value: modelValue })"
    class="ds-body-sm inline-flex min-h-8 max-w-full cursor-text items-center rounded-md border border-transparent px-2 text-left hover:border-line-input hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
    @click.stop="begin"
    @keydown.enter.stop.prevent="begin"
    @keydown.f2.stop.prevent="begin"
  >
    <slot>{{ modelValue }}</slot>
  </span>
</template>
