<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import ItemPanel from '@/components/views/lists/ItemPanel.vue'
import ParentDialog from '@/components/views/lists/ParentDialog.vue'
import { useMediaQuery } from '@/composables/useMediaQuery'
import type { provideItemPanelHost } from '@/composables/itemPanelHost'

const props = defineProps<{ host: ReturnType<typeof provideItemPanelHost> }>()
const session = computed(() => props.host.session.value)
const narrow = useMediaQuery('(max-width: 767px)')
const parentOpen = ref(false)
watch(session, () => {
  parentOpen.value = false
})
const draft = computed({
  get: () => session.value?.panel.draft.value ?? null,
  set: (value) => {
    if (session.value) session.value.panel.draft.value = value
  },
})
async function close() {
  const current = session.value
  if (!current) return
  await current.panel.closeItem()
  props.host.clear(current)
  current.dispose()
}
async function chooseParent(id: string) {
  parentOpen.value = false
  await session.value?.chooseParent(id)
}
</script>

<template>
  <template v-if="session">
    <ItemPanel
      v-model:draft="draft"
      :open="session.panel.isOpen.value"
      :mode="narrow ? 'fullscreen' : session.mode.value"
      :statuses="session.statuses.value"
      :fields="session.fields.value"
      :types="session.types.value"
      :readonly="session.readonly.value"
      :state="session.panel.state.value"
      :dirty="session.panel.dirty.value"
      :error="session.panel.error.value"
      :crumbs="session.crumbs.value"
      :parent="session.panel.parent.value"
      :children="session.panel.children.value"
      :notifications="session.notifications.value"
      :position="session.position.value"
      :archived="Boolean(draft?.archivedAt)"
      :convert-checklist-entry="session.addChild"
      @close="close"
      @field="session.panel.setField"
      @navigate="session.navigate"
      @mode="(mode) => (session!.panel.modeOverride.value = mode)"
      @choose-parent="parentOpen = true"
      @open-item="session.panel.openItem"
      @add-child="session.addChild"
      @retry="session.panel.save"
      @restore="session.restore"
    />
    <ParentDialog
      :open="parentOpen"
      :item="draft"
      :choices="session.choices()"
      :busy="false"
      stacked
      @close="parentOpen = false"
      @submit="chooseParent"
    />
  </template>
</template>
