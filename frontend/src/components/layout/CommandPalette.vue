<script setup lang="ts">
import { computed, nextTick, ref, watch, type Component } from 'vue'
import {
  DialogContent,
  DialogDescription,
  DialogOverlay,
  DialogPortal,
  DialogRoot,
  DialogTitle,
  ListboxContent,
  ListboxFilter,
  ListboxGroup,
  ListboxGroupLabel,
  ListboxItem,
  ListboxRoot,
} from 'reka-ui'
import { ArrowRight, CircleDot, Command, List, Search, Zap } from '@/components/icons'
import Kbd from '@/components/ds/Kbd.vue'
import type { PaletteItem } from '@/lib/palette'
import { matches } from '@/lib/search'
import { t } from '@/i18n'

/**
 * `⌘K` palette: items, actions, lists and pages, entirely from the keyboard. `⌘↵` opens the result
 * to the side (new tab) when it has an address.
 */
const props = defineProps<{
  open: boolean
  navigation: PaletteItem[]
  actions: PaletteItem[]
  lists?: PaletteItem[]
  /** Items of the lists, filtered here; absent as long as nothing is typed. */
  items?: PaletteItem[]
  loadingItems?: boolean
}>()
const emit = defineEmits<{ close: [] }>()

const MAX_ITEMS = 8
const query = ref('')
const root = ref<InstanceType<typeof ListboxRoot>>()
const highlighted = ref<PaletteItem | null>(null)

type Group = { id: string; label: string; icon: Component; entries: PaletteItem[] }
const groups = computed<Group[]>(() => {
  const term = query.value.trim()
  const pick = (entries: PaletteItem[] = []) =>
    term
      ? entries.filter((entry) => matches(`${entry.label} ${entry.description ?? ''}`, term))
      : entries
  const found = term ? pick(props.items).slice(0, MAX_ITEMS) : []
  return [
    { id: 'items', label: t('common.items'), icon: CircleDot, entries: found },
    { id: 'actions', label: t('common.actions'), icon: Zap, entries: pick(props.actions) },
    { id: 'lists', label: t('common.lists'), icon: List, entries: pick(props.lists) },
    { id: 'pages', label: t('palette.pages'), icon: ArrowRight, entries: pick(props.navigation) },
  ].filter((group) => group.entries.length)
})
const empty = computed(() => !groups.value.length)

function close() {
  query.value = ''
  highlighted.value = null
  emit('close')
}
function choose(entry: PaletteItem) {
  entry.action?.()
  close()
}
function openBeside(entry: PaletteItem | null) {
  if (!entry?.to) return
  window.open(entry.to, '_blank', 'noopener')
  close()
}
function onKeydown(event: KeyboardEvent) {
  if (event.key === 'Enter' && (event.metaKey || event.ctrlKey)) {
    event.preventDefault()
    event.stopPropagation()
    openBeside(highlighted.value)
  }
}
function onHighlight(event: { value?: unknown } | undefined) {
  highlighted.value = (event?.value as PaletteItem | undefined) ?? null
}
watch(query, async () => {
  await nextTick()
  root.value?.highlightFirstItem()
})
// Items can load after the user has typed: Enter must still open the first result.
// A result that is already highlighted stays so, because the user may have chosen it.
watch(groups, async () => {
  await nextTick()
  if (!root.value?.highlightedElement?.isConnected) root.value?.highlightFirstItem()
})
watch(
  () => props.open,
  async (open) => {
    if (!open) return
    await nextTick()
    root.value?.highlightFirstItem()
  },
)
</script>

<template>
  <div class="contents">
    <DialogRoot :open="open" @update:open="(value: boolean) => !value && close()">
      <DialogPortal force-mount>
        <DialogOverlay
          class="fixed inset-0 z-50 bg-scrim/55 data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:animate-in data-[state=open]:fade-in-0"
        />
        <DialogContent
          class="fixed top-[8vh] left-1/2 z-50 w-[min(42rem,calc(100vw-1rem))] -translate-x-1/2 overflow-hidden rounded-xl border bg-popover text-popover-foreground shadow-lg outline-none data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:animate-in data-[state=open]:fade-in-0"
        >
          <DialogTitle class="sr-only">{{ t('palette.title') }}</DialogTitle>
          <DialogDescription class="sr-only">
            {{ t('palette.hint') }}
          </DialogDescription>
          <ListboxRoot ref="root" highlight-on-hover @highlight="onHighlight">
            <div class="flex items-center gap-3 border-b px-4">
              <Search class="size-4 shrink-0 text-ic-secondary" aria-hidden="true" />
              <ListboxFilter
                v-model="query"
                auto-focus
                :aria-label="t('palette.title')"
                :placeholder="t('palette.placeholder')"
                autocomplete="off"
                class="ds-body h-12 min-w-0 flex-1 bg-transparent outline-none placeholder:text-fg-tertiary"
                @keydown="onKeydown"
              />
              <Kbd class="hidden sm:inline-flex">{{ t('shortcuts.key.escape') }}</Kbd>
            </div>
            <ListboxContent class="max-h-[min(24rem,60vh)] overflow-y-auto p-2">
              <p
                v-if="loadingItems && query"
                role="status"
                class="ds-caption px-2 py-1 text-fg-tertiary"
              >
                {{ t('palette.searching') }}
              </p>
              <p
                v-if="empty"
                role="status"
                class="ds-body-sm p-8 text-center text-fg-tertiary break-words"
              >
                {{ t('palette.noResults', { query }) }}
              </p>
              <ListboxGroup v-for="group in groups" :key="group.id" class="mb-1">
                <ListboxGroupLabel class="ds-overline px-2 py-1.5 text-fg-tertiary">{{
                  group.label
                }}</ListboxGroupLabel>
                <ListboxItem
                  v-for="entry in group.entries"
                  :key="`${group.id}:${entry.label}:${entry.to ?? ''}`"
                  :value="entry"
                  class="ds-body-sm flex min-h-10 cursor-default items-center gap-3 rounded-lg px-2 py-1.5 outline-none data-[highlighted]:bg-selected data-[highlighted]:text-fg-brand"
                  @select="choose(entry)"
                >
                  <component
                    :is="group.icon"
                    class="size-4 shrink-0 text-ic-secondary"
                    aria-hidden="true"
                  />
                  <span class="min-w-0 flex-1">
                    <span class="ds-body-sm-strong block truncate" :title="entry.label">{{
                      entry.label
                    }}</span>
                    <span
                      v-if="entry.description"
                      class="ds-caption block truncate text-fg-tertiary"
                      :title="entry.description"
                      >{{ entry.description }}</span
                    >
                  </span>
                </ListboxItem>
              </ListboxGroup>
            </ListboxContent>
            <footer
              class="ds-caption flex flex-wrap items-center gap-x-4 gap-y-1 border-t bg-subtle px-4 py-2 text-fg-tertiary"
            >
              <span class="flex items-center gap-1"
                ><Kbd>↑</Kbd><Kbd>↓</Kbd> {{ t('palette.navigate') }}</span
              >
              <span class="flex items-center gap-1"><Kbd>↵</Kbd> {{ t('palette.open') }}</span>
              <span class="flex items-center gap-1"
                ><Kbd><Command class="size-3" aria-hidden="true" /></Kbd><Kbd>↵</Kbd>
                {{ t('palette.openAside') }}</span
              >
              <span class="flex items-center gap-1"
                ><Kbd>{{ t('shortcuts.key.escape') }}</Kbd> {{ t('palette.close') }}</span
              >
            </footer>
          </ListboxRoot>
        </DialogContent>
      </DialogPortal>
    </DialogRoot>
  </div>
</template>
