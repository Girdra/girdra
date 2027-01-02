<script setup lang="ts">
import SelectField from '@/components/ds/SelectField.vue'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { Search, X } from '@/components/icons'
import {
  api,
  type GlobalSearchResult,
  type OrganizationFolder,
  type OrganizationList,
  type OrganizationSpace,
} from '@/lib/api'
import Button from '@/components/ui/Button.vue'
import { itemParam } from '@/lib/locations'
import type { PaletteItem } from '@/lib/palette'
import { useTaskTypes } from '@/composables/useTaskTypes'
import { t } from '@/i18n'

const props = defineProps<{
  lists: Pick<OrganizationList, 'id' | 'name' | 'statuses' | 'folderId' | 'archivedAt'>[]
  folders: OrganizationFolder[]
  spaces: OrganizationSpace[]
  items: PaletteItem[]
}>()
const { labelOf, load: loadTypes } = useTaskTypes()
const query = ref('')
const listId = ref('')
const type = ref('')
const status = ref('')
const includeArchived = ref(false)
const mobileOpen = ref(false)
const results = ref<GlobalSearchResult[]>([])
const searching = ref(false)
const error = ref(false)
let debounce: ReturnType<typeof setTimeout> | undefined
let requestVersion = 0

const filteredStatuses = computed(() => {
  const statuses = props.lists.flatMap((list) => list.statuses ?? [])
  return [...new Set(statuses.map((entry) => entry.name))]
})
const navigationResults = computed(() => {
  const needle = fold(query.value.trim())
  if (!needle) return []
  const pages = props.items.filter((item) => fold(item.label).includes(needle))
  const folders = props.folders.flatMap((folder) => {
    if (!fold(folder.name).includes(needle)) return []
    const list = props.lists.find((entry) => entry.folderId === folder.id && !entry.archivedAt)
    if (!list) return []
    const space = props.spaces.find((entry) => entry.id === folder.spaceId)
    return [
      {
        label: folder.name,
        description: t('search.folderIn', { space: space?.name ?? t('common.space') }),
        to: `/lists?listId=${encodeURIComponent(list.id)}`,
      },
    ]
  })
  return [...pages, ...folders]
})

async function search(value: string) {
  const q = value.trim()
  if (q) void loadTypes()
  const current = ++requestVersion
  if (!q) {
    results.value = []
    searching.value = false
    error.value = false
    return
  }
  searching.value = true
  error.value = false
  try {
    const found = await api.globalSearchItems({
      q,
      listId: listId.value || undefined,
      type: type.value.trim() || undefined,
      status: status.value || undefined,
      includeArchived: includeArchived.value,
    })
    if (current === requestVersion) results.value = found
  } catch {
    if (current === requestVersion) {
      results.value = []
      error.value = true
    }
  } finally {
    if (current === requestVersion) searching.value = false
  }
}

function scheduleSearch() {
  requestVersion++
  if (debounce) clearTimeout(debounce)
  if (!query.value.trim()) {
    results.value = []
    searching.value = false
  }
  debounce = setTimeout(() => void search(query.value), 180)
}

watch([query, listId, type, status, includeArchived], scheduleSearch)
onBeforeUnmount(() => {
  if (debounce) clearTimeout(debounce)
  requestVersion++
})

function resultPath(result: GlobalSearchResult) {
  return `/lists?listId=${encodeURIComponent(result.item.listId)}&item=${encodeURIComponent(itemParam(result.item))}`
}

function clearSearch() {
  query.value = ''
  mobileOpen.value = false
}

function highlightParts(text: string, needle: string) {
  const foldedText = fold(text)
  const foldedNeedle = fold(needle.trim())
  const start = foldedNeedle ? foldedText.indexOf(foldedNeedle) : -1
  if (start < 0) return [{ text, highlighted: false }]
  const end = start + foldedNeedle.length
  return [
    { text: text.slice(0, start), highlighted: false },
    { text: text.slice(start, end), highlighted: true },
    { text: text.slice(end), highlighted: false },
  ].filter((part) => part.text)
}

function fold(value: string) {
  return value
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .toLowerCase()
}
</script>

<template>
  <div class="relative w-auto sm:w-full sm:max-w-md">
    <Button
      variant="ghost"
      size="icon"
      class="sm:hidden"
      :aria-label="t('search.open')"
      @click="mobileOpen = !mobileOpen"
      ><Search
    /></Button>
    <div
      :class="[
        mobileOpen
          ? 'absolute right-0 top-10 z-40 w-[min(24rem,calc(100vw-1rem))] sm:static sm:z-auto sm:w-full'
          : 'hidden sm:block sm:w-full sm:max-w-md',
      ]"
    >
      <Search
        class="pointer-events-none absolute left-3 top-1/2 size-4 -translate-y-1/2 text-muted-foreground"
      />
      <label for="global-search" class="sr-only">{{ t('search.title') }}</label>
      <input
        id="global-search"
        v-model="query"
        class="h-10 w-full rounded-lg border bg-background pl-9 pr-9 text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring"
        :placeholder="t('search.placeholder')"
        autocomplete="off"
      />
      <Button
        v-if="query"
        variant="ghost"
        size="icon"
        class="absolute right-0 top-0 size-10"
        :aria-label="t('search.clear')"
        @click="clearSearch"
        ><X
      /></Button>
      <div
        v-if="query"
        class="absolute inset-x-0 top-12 z-30 max-h-[min(70vh,32rem)] overflow-y-auto rounded-lg border bg-card p-2 shadow-lg"
        :aria-label="t('search.filters')"
      >
        <div class="grid grid-cols-2 gap-2 border-b pb-2">
          <label class="text-xs text-muted-foreground">
            {{ t('common.list') }}
            <SelectField
              v-model="listId"
              data-testid="global-search-list"
              :aria-label="t('common.list')"
              class="mt-1 h-8"
              :options="[
                { value: '', label: t('search.allLists') },
                ...lists.map((list) => ({ value: list.id, label: list.name })),
              ]"
            />
          </label>
          <label class="text-xs text-muted-foreground">
            {{ t('common.type') }}
            <input
              v-model="type"
              data-testid="global-search-type"
              class="mt-1 h-8 w-full rounded border bg-background px-2 text-sm"
              :placeholder="t('search.allTypes')"
            />
          </label>
          <label class="text-xs text-muted-foreground">
            {{ t('common.status') }}
            <SelectField
              v-model="status"
              data-testid="global-search-status"
              :aria-label="t('common.status')"
              class="mt-1 h-8"
              :options="[
                { value: '', label: t('search.allStatuses') },
                ...filteredStatuses.map((value) => ({ value, label: value })),
              ]"
            />
          </label>
          <label class="flex items-center gap-2 self-end pb-2 text-xs">
            <input v-model="includeArchived" type="checkbox" />
            {{ t('search.includeArchived') }}
          </label>
        </div>
        <p v-if="searching" class="px-2 py-3 text-sm text-muted-foreground" aria-live="polite">
          {{ t('search.searching') }}
        </p>
        <template v-if="navigationResults.length">
          <p class="px-2 py-1 text-xs font-semibold uppercase text-muted-foreground">
            {{ t('search.navigation') }}
          </p>
          <RouterLink
            v-for="item in navigationResults"
            :key="item.label"
            :to="item.to ?? '/'"
            class="block rounded-md px-2 py-2 hover:bg-accent"
            @click="clearSearch"
          >
            <span class="text-sm font-medium">{{ item.label }}</span>
            <span v-if="item.description" class="ml-2 text-xs text-muted-foreground">{{
              item.description
            }}</span>
          </RouterLink>
        </template>
        <p v-else-if="error" class="px-2 py-3 text-sm text-destructive" role="alert">
          {{ t('search.unavailable') }}
        </p>
        <p
          v-else-if="!results.length && !navigationResults.length"
          class="px-2 py-3 text-sm text-muted-foreground"
        >
          {{ t('search.empty') }}
        </p>
        <RouterLink
          v-for="result in results"
          :key="result.item.id"
          :to="resultPath(result)"
          class="block rounded-md px-2 py-2 hover:bg-accent"
          @click="clearSearch"
        >
          <span class="block text-sm font-medium">{{ result.item.title }}</span>
          <span class="block text-xs text-muted-foreground">
            {{ labelOf(result.item.type) }} · {{ result.item.status }}
          </span>
          <span class="block text-xs text-muted-foreground">
            <template
              v-for="(part, index) in highlightParts(result.excerpt, result.highlight || query)"
              :key="index"
            >
              <mark v-if="part.highlighted" class="rounded bg-yellow-200 text-foreground">{{
                part.text
              }}</mark>
              <template v-else>{{ part.text }}</template>
            </template>
          </span>
        </RouterLink>
      </div>
    </div>
  </div>
</template>
