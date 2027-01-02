<script setup lang="ts">
import { useId, type Component } from 'vue'
import { Pencil } from '@/components/icons'
import { cn } from '@/lib/utils'
import TruncatedText from './TruncatedText.vue'
import { t } from '@/i18n'

/**
 * Property of an item: label and value that can be edited in place. States: default, hover, editing
 * (`editing`), error (`error`) and empty (`empty`, shows `placeholder`).
 */
const props = withDefaults(
  defineProps<{
    label: string
    icon?: Component
    empty?: boolean
    placeholder?: string
    error?: string
    readonly?: boolean
  }>(),
  { placeholder: t('common.empty') },
)
const editing = defineModel<boolean>('editing', { default: false })
const emit = defineEmits<{ cancel: [] }>()
const errorId = useId()

function cancel() {
  editing.value = false
  emit('cancel')
}
</script>

<template>
  <div class="group grid min-w-0 grid-cols-[minmax(0,8rem)_minmax(0,1fr)] items-start gap-2">
    <div class="ds-body-sm flex h-8 min-w-0 items-center gap-2 text-fg-secondary">
      <component :is="icon" v-if="icon" class="size-4 shrink-0" aria-hidden="true" />
      <TruncatedText :text="label" />
    </div>
    <div class="min-w-0" @keydown.esc.stop="editing && cancel()">
      <div v-if="editing" class="min-h-8"><slot name="editor" :cancel="cancel" /></div>
      <component
        :is="readonly ? 'div' : 'button'"
        v-else
        :type="readonly ? undefined : 'button'"
        :aria-label="readonly ? undefined : t('common.editNamed', { name: label })"
        :aria-invalid="error ? 'true' : undefined"
        :aria-describedby="error ? errorId : undefined"
        :class="
          cn(
            'ds-body-sm flex min-h-8 w-full min-w-0 items-center gap-2 rounded-md border border-transparent px-2 py-1 text-left',
            !readonly &&
              'hover:bg-hover focus-visible:border-line-focus focus-visible:outline-none focus-visible:shadow-focus',
            error && 'border-line-danger',
          )
        "
        @click="!readonly && (editing = true)"
      >
        <span class="min-w-0 flex-1 break-words">
          <slot v-if="!empty" />
          <span v-else class="text-fg-tertiary">{{ placeholder }}</span>
        </span>
        <Pencil
          v-if="!readonly"
          class="size-3.5 shrink-0 text-ic-secondary opacity-0 group-hover:opacity-100 group-focus-within:opacity-100"
          aria-hidden="true"
        />
      </component>
      <p v-if="error" :id="errorId" role="alert" class="ds-caption mt-1 px-2 text-fg-danger">
        {{ error }}
      </p>
    </div>
  </div>
</template>
