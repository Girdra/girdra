<script setup lang="ts">
import { nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'

const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{ close: []; openAutoFocus: [event: Event] }>()
const root = ref<HTMLElement | null>(null)
let previous: HTMLElement | null = null

onMounted(() => {
  watch(
    () => props.open,
    async (open) => {
      if (!open) {
        if (root.value?.contains(document.activeElement) && previous?.isConnected) previous.focus()
        return
      }
      previous = document.activeElement instanceof HTMLElement ? document.activeElement : null
      await nextTick()
      if (!props.open || !root.value) return
      const event = new Event('openAutoFocus', { cancelable: true })
      emit('openAutoFocus', event)
      if (!event.defaultPrevented) root.value.focus()
    },
    { immediate: true },
  )
})

onBeforeUnmount(() => {
  if (root.value?.contains(document.activeElement) && previous?.isConnected) previous.focus()
})

function escape(event: KeyboardEvent) {
  if (event.defaultPrevented) return
  event.preventDefault()
  event.stopPropagation()
  emit('close')
}
</script>

<template>
  <aside
    v-if="open"
    ref="root"
    role="dialog"
    aria-modal="false"
    tabindex="-1"
    data-state="open"
    @keydown.esc="escape"
  >
    <slot />
  </aside>
</template>
