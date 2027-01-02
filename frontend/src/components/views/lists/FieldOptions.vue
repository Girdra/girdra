<script setup lang="ts">
import { computed } from 'vue'
import { Check, ChevronDown } from '@/components/icons'
import { PopoverRoot, PopoverTrigger, PopoverPortal, PopoverContent } from 'reka-ui'
import TagChips from '@/components/ds/TagChips.vue'
import { t } from '@/i18n'

const props = defineProps<{
  options: string[]
  selected: string[]
  label: string
  id?: string
  readonly?: boolean
}>()
const emit = defineEmits<{ change: [values: string[]] }>()
const selectedValues = computed(() => new Set(props.selected))
function toggle(option: string) {
  const values = new Set(props.selected)
  if (values.has(option)) values.delete(option)
  else values.add(option)
  emit('change', [...values])
}
</script>

<template>
  <PopoverRoot>
    <PopoverTrigger as-child>
      <button
        :id="id"
        type="button"
        :disabled="readonly"
        :aria-label="label"
        data-no-drag
        class="flex min-h-8 max-w-full items-center gap-1.5 rounded-md border border-transparent px-1.5 text-left hover:border-line-input hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none disabled:hover:bg-transparent"
        @click.stop
      >
        <TagChips v-if="selected.length" :tags="selected" />
        <span v-else class="ds-body-sm text-fg-tertiary">{{ t('field.choosePlaceholder') }}</span>
        <ChevronDown
          v-if="!readonly"
          class="size-3.5 shrink-0 text-fg-tertiary"
          aria-hidden="true"
        />
      </button>
    </PopoverTrigger>
    <PopoverPortal>
      <PopoverContent
        v-if="!readonly"
        :side-offset="4"
        align="start"
        class="z-[70] max-h-64 min-w-48 overflow-auto rounded-lg border border-line-subtle bg-background p-1 shadow-lg"
      >
        <p class="ds-caption px-2 py-1 text-fg-tertiary">{{ t('field.selectValues') }}</p>
        <button
          v-for="option in options"
          :key="option"
          type="button"
          role="checkbox"
          :aria-checked="selectedValues.has(option)"
          class="ds-body-sm flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left hover:bg-hover focus-visible:bg-hover focus-visible:outline-none"
          @click="toggle(option)"
        >
          <span class="grid size-4 shrink-0 place-items-center rounded border border-line-input">
            <Check
              v-if="selectedValues.has(option)"
              class="size-3.5 text-fg-brand"
              aria-hidden="true"
            />
          </span>
          {{ option }}
        </button>
        <p v-if="!options.length" class="ds-caption px-2 py-1 text-fg-tertiary">
          {{ t('field.noOptions') }}
        </p>
      </PopoverContent>
    </PopoverPortal>
  </PopoverRoot>
</template>
