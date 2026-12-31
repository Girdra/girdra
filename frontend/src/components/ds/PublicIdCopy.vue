<script setup lang="ts">
import { ref } from 'vue'
import { t } from '@/i18n'

const props = defineProps<{ publicId: string }>()
const status = ref('')

async function copy() {
  try {
    await navigator.clipboard.writeText(props.publicId)
    status.value = t('publicId.copied', { id: props.publicId })
  } catch {
    status.value = t('publicId.copyFailed', { id: props.publicId })
  }
}
</script>

<template>
  <button
    type="button"
    data-no-drag
    class="inline-flex shrink-0 items-center rounded px-1 font-mono text-xs font-medium text-fg-tertiary hover:bg-hover hover:text-fg-primary focus-visible:shadow-focus focus-visible:outline-none"
    :aria-label="t('publicId.copyLabel', { id: publicId })"
    :title="t('publicId.copy', { id: publicId })"
    @click.stop="copy"
  >
    {{ publicId }}
  </button>
  <span class="sr-only" role="status" aria-live="polite">{{ status }}</span>
</template>
