<script setup lang="ts">
import { ref } from 'vue'

const props = defineProps<{ publicId: string }>()
const status = ref('')

async function copy() {
  try {
    await navigator.clipboard.writeText(props.publicId)
    status.value = `Référence ${props.publicId} copiée.`
  } catch {
    status.value = `Copie impossible pour ${props.publicId}.`
  }
}
</script>

<template>
  <button
    type="button"
    data-no-drag
    class="inline-flex shrink-0 items-center rounded px-1 font-mono text-xs font-medium text-fg-tertiary hover:bg-hover hover:text-fg-primary focus-visible:shadow-focus focus-visible:outline-none"
    :aria-label="`Copier l’identifiant ${publicId}`"
    :title="`Copier ${publicId}`"
    @click.stop="copy"
  >
    {{ publicId }}
  </button>
  <span class="sr-only" role="status" aria-live="polite">{{ status }}</span>
</template>
