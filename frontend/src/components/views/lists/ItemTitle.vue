<script setup lang="ts">
import { ref } from 'vue'
import InlineText from '@/components/views/lists/InlineText.vue'
import { t } from '@/i18n'

/**
 * Title of an item in a view: a real link to the item. A click or Enter opens it in place; a click
 * with a modifier key or the middle button keeps what the browser does with a link (new tab). F2,
 * or `start` from the actions menu, turns the title into a field.
 */
const props = defineProps<{
  title: string
  href: string
  readonly?: boolean
  start?: boolean
}>()
const emit = defineEmits<{ open: []; save: [title: string]; done: [] }>()
const renaming = ref(false)

function click(event: MouseEvent) {
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
  event.preventDefault()
  emit('open')
}
function rename() {
  if (!props.readonly) renaming.value = true
}
function done() {
  renaming.value = false
  emit('done')
}
</script>

<template>
  <span>
    <InlineText
      v-if="!readonly && (start || renaming)"
      :model-value="title"
      :label="t('item.titleOf', { title })"
      start
      @done="done"
      @save="emit('save', $event)"
    />
    <!-- `data-drag-handle`: the row can still be dragged by its title. -->
    <a
      v-else
      :href="href"
      draggable="false"
      data-drag-handle
      class="ds-body-sm inline-flex min-h-8 max-w-full items-center rounded-md border border-transparent px-2 text-left hover:underline focus-visible:shadow-focus focus-visible:outline-none"
      @click.stop="click"
      @keydown.f2.stop.prevent="rename"
      >{{ title }}</a
    >
  </span>
</template>
