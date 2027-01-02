<script setup lang="ts">
import { ref } from 'vue'
import { ChevronDown, Link2 } from '@/components/icons'
import { PopoverRoot, PopoverTrigger, PopoverPortal, PopoverContent } from 'reka-ui'
import RelationPicker from '@/components/views/lists/RelationPicker.vue'
import { fieldDisplay } from '@/lib/customFields'
import type { CustomValue } from '@/lib/api'
import { t } from '@/i18n'

defineProps<{ value?: CustomValue; label: string; id?: string }>()
const emit = defineEmits<{ change: [value: CustomValue | null] }>()
const open = ref(false)
function select(value: CustomValue | null) {
  emit('change', value)
  open.value = false
}
</script>

<template>
  <PopoverRoot v-model:open="open">
    <PopoverTrigger as-child>
      <button
        :id="id"
        type="button"
        :aria-label="label"
        data-no-drag
        class="ds-body-sm flex min-h-8 max-w-full items-center gap-1.5 rounded-md border border-transparent px-2 text-left hover:border-line-input hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
        @click.stop
      >
        <Link2 class="size-3.5 shrink-0 text-fg-tertiary" aria-hidden="true" />
        <span class="truncate" :class="!value && 'text-fg-tertiary'">
          {{ fieldDisplay(value) || t('field.linkPlaceholder') }}
        </span>
        <ChevronDown class="size-3.5 shrink-0 text-fg-tertiary" aria-hidden="true" />
      </button>
    </PopoverTrigger>
    <PopoverPortal>
      <PopoverContent
        :side-offset="4"
        align="start"
        class="z-[70] w-80 max-w-[90vw] rounded-lg border border-line-subtle bg-background p-3 shadow-lg"
      >
        <RelationPicker :value="value" :label="label" @change="select" />
      </PopoverContent>
    </PopoverPortal>
  </PopoverRoot>
</template>
