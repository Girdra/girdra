<script setup lang="ts">
import { computed, inject, nextTick, ref } from 'vue'
import type { RouteLocationRaw } from 'vue-router'
import { Eye, EyeOff, Paperclip, Plus } from '@/components/icons'
import StatusIcon from '@/components/ds/StatusIcon.vue'
import TagChips from '@/components/ds/TagChips.vue'
import PublicIdCopy from '@/components/ds/PublicIdCopy.vue'
import ItemTypeChip from '@/components/views/lists/ItemTypeChip.vue'
import ItemPullRequestBadges from '@/components/views/lists/ItemPullRequestBadges.vue'
import ChecklistProgressBadge from '@/components/views/lists/ChecklistProgressBadge.vue'
import ItemAssignees from '@/components/views/lists/ItemAssignees.vue'
import FieldCell from '@/components/views/lists/FieldCell.vue'
import ItemActionsMenu from '@/components/menu/ItemActionsMenu.vue'
import ItemContextMenu from '@/components/menu/ItemContextMenu.vue'
import InlineDate from '@/components/views/lists/InlineDate.vue'
import ItemTitle from '@/components/views/lists/ItemTitle.vue'
import ShowMoreRows from '@/components/views/lists/ShowMoreRows.vue'
import { renderWindow, useRenderLimits } from '@/lib/renderWindow'
import { reportRendered } from '@/composables/useRenderedItems'
import { LIST_CONTEXT_KEY, type ListContext } from '@/composables/useListContext'
import { useFlip } from '@/composables/useFlip'
import { useSortable, type SortableDrop } from '@/composables/useSortable'
import type { CustomValue, ListStatus, OrganizationField, OrganizationItem } from '@/lib/api'
import { statusColor, type BoardColumn } from '@/lib/board'
import { fieldIdOf, isFieldColumn } from '@/lib/customFields'
import type { MenuEntry } from '@/lib/itemMenu'
import { itemDueAt, itemTitle, itemType } from '@/lib/listViews'
import { statusKind } from '@/lib/statusKind'
import { toneOf } from '@/lib/tones'
import { cn } from '@/lib/utils'
import { t } from '@/i18n'

const props = defineProps<{
  columns: BoardColumn[]
  attachmentCounts?: Record<string, number>
  statuses: ListStatus[]
  /** False when a sort is active: a drop then changes the status only, not the position. */
  manualOrder: boolean
  /** Read-only list. */
  readonly: boolean
  /** Cards that can be moved from one column to another; by default, those that can be edited. */
  movable?: (item: OrganizationItem) => boolean
  selectedId: string
  linkFor: (item: OrganizationItem) => RouteLocationRaw | undefined
  /** Actions available on a card (“⋯” menu and right click). */
  menuFor: (item: OrganizationItem) => MenuEntry[]
  /** Card whose title is being edited, or whose date opens, at the request of the menu. */
  renamingId?: string
  pickingDueId?: string
  /** Statuses explicitly visible in this view; empty means all. */
  visibleStatuses?: string[]
  /** Columns of the view; custom fields follow this order on the cards. */
  columnIds?: string[]
  fieldById?: Map<string, OrganizationField>
  /** Empty columns shown: a setting saved with the view. */
  showEmpty?: boolean
}>()
const attachmentCountFor = (id: string) => props.attachmentCounts?.[id] ?? 0
const attachmentCountLabel = (id: string) => {
  const count = attachmentCountFor(id)
  return t('board.attachments', { count })
}
const emit = defineEmits<{
  move: [item: OrganizationItem, status: string, index: number, column: OrganizationItem[]]
  action: [item: OrganizationItem, id: string]
  endEdit: []
  rename: [item: OrganizationItem, title: string]
  dueDay: [item: OrganizationItem, day: string]
  add: [status: string, title: string]
  select: [id: string]
  showEmpty: [show: boolean]
}>()

const zoneOf = (key: string) => `col:${key}`
const column = (zone: string) => props.columns.find((entry) => zoneOf(entry.key) === zone)
const itemById = (id: string) =>
  props.columns.flatMap((entry) => entry.items).find((item) => item.id === id)
const context = inject<ListContext>(LIST_CONTEXT_KEY)
const contextEditable =
  context?.editable ?? ((item: OrganizationItem) => !props.readonly && !item.sourceRef)
const changeField =
  context?.changeField ??
  ((_item: OrganizationItem, _field: OrganizationField, _value: CustomValue | null) => undefined)
const invalidField = context?.invalidField ?? ((_message: string) => undefined)
const editable = (item: OrganizationItem) => contextEditable(item)
const canMove = (item: OrganizationItem) => (props.movable ?? editable)(item)
const customColumns = () =>
  (props.columnIds ?? [])
    .filter(isFieldColumn)
    .map((column) => props.fieldById?.get(fieldIdOf(column)))
    .filter((field): field is OrganizationField => Boolean(field) && field.type !== 'tags')
const tagsField = computed(() =>
  [...(props.fieldById?.values() ?? [])].find(
    (field) => field.type === 'tags' && props.columnIds?.includes(`field:${field.id}`),
  ),
)

const sortable = useSortable({
  zones: () => props.columns.map((entry) => zoneOf(entry.key)),
  count: (zone) => column(zone)?.items.length ?? 0,
  canDrag: (id) => {
    const item = itemById(id)
    return Boolean(item) && canMove(item!)
  },
  label: (id) => {
    const item = itemById(id)
    return item ? t('board.cardNamed', { title: itemTitle(item) }) : t('board.card')
  },
  zoneLabel: (zone) => t('board.columnZone', { column: column(zone)?.label ?? '' }),
  onDrop: (drop: SortableDrop) => {
    const item = itemById(drop.id)
    const target = column(drop.to)
    if (!item || !target) return
    const sameColumn = drop.from === drop.to
    if (!props.manualOrder && sameColumn) return
    const index = props.manualOrder
      ? drop.index
      : target.items.filter((c) => c.id !== item.id).length
    emit('move', item, target.key, index, target.items)
  },
})

const adding = ref('')
const draft = ref('')
const addInput = ref<HTMLInputElement[]>([])
async function openAdd(key: string) {
  adding.value = key
  draft.value = ''
  await nextTick()
  addInput.value[0]?.focus()
}
function submitAdd(key: string) {
  const title = draft.value.trim()
  if (!title) return
  emit('add', key, title)
  draft.value = ''
}

const moveTargets = computed(() => props.columns.filter((entry) => entry.defined))
/** Hide empty columns: a setting of the view, saved with it. */
const hideEmpty = computed(() => !props.showEmpty)
const { limitOf, showMore } = useRenderLimits()
/** Mounted cards of a column: a window, plus the card that is open or being renamed. */
const windows = computed(() =>
  Object.fromEntries(
    props.columns.map((column) => [
      column.key,
      renderWindow(
        column.items,
        limitOf(column.key),
        (item) => item.id === props.selectedId || item.id === props.renamingId,
      ),
    ]),
  ),
)
const windowOf = (column: BoardColumn) => windows.value[column.key] ?? []
reportRendered(context?.reportRendered, 'board', () =>
  Object.values(windows.value).flatMap((entries) => entries.map((entry) => entry.row.id)),
)
const shownColumns = computed(() =>
  (props.visibleStatuses?.length
    ? props.columns.filter((entry) => props.visibleStatuses!.includes(entry.key))
    : props.columns
  ).filter((entry) =>
    hideEmpty.value &&
    !sortable.grabbed.value &&
    props.columns.some((entry) => entry.items.length || adding.value === entry.key)
      ? entry.items.length || adding.value === entry.key
      : true,
  ),
)
const emptyCount = computed(() => props.columns.filter((entry) => !entry.items.length).length)
const kindOf = (col: BoardColumn) => statusKind(props.statuses, col.key)
const root = ref<HTMLElement | null>(null)
useFlip(root)
</script>

<template>
  <div ref="root">
    <p class="sr-only" aria-live="assertive" role="status">{{ sortable.announcement.value }}</p>
    <div v-if="emptyCount" class="mb-2 flex justify-end">
      <button
        type="button"
        class="ds-body-sm inline-flex min-h-11 shrink-0 items-center gap-1.5 rounded-lg border border-line-input bg-surface px-2.5 hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none md:min-h-8"
        :aria-pressed="hideEmpty"
        @click="emit('showEmpty', hideEmpty)"
      >
        <component :is="hideEmpty ? Eye : EyeOff" class="size-3.5" aria-hidden="true" />
        {{ hideEmpty ? t('board.showEmpty') : t('board.hideEmpty') }}
      </button>
    </div>
    <div
      class="flex min-w-full items-stretch gap-3 overflow-x-auto overscroll-x-contain pb-3"
      role="group"
      :aria-label="t('board.columns')"
    >
      <section
        v-for="col in shownColumns"
        :key="col.key || 'none'"
        v-bind="sortable.zoneProps(zoneOf(col.key))"
        class="flex min-w-[min(17rem,calc(100vw-2rem))] flex-1 flex-col rounded-lg bg-subtle sm:max-w-96 sm:min-w-64"
        :aria-label="t('board.column', { name: col.label })"
      >
        <header class="flex items-center gap-2 px-2 py-2">
          <!-- Column header: status pill in capitals, then the count. -->
          <span
            :class="
              cn(
                'inline-flex h-6 min-w-0 items-center gap-1.5 rounded-md px-2 text-[0.6875rem] font-semibold tracking-wide uppercase',
                'text-fg-secondary',
              )
            "
          >
            <StatusIcon
              :kind="kindOf(col)"
              class="size-3.5"
              :tone="toneOf(col.color)"
              :style="
                !toneOf(col.color) && statusColor(col.color)
                  ? { color: statusColor(col.color) }
                  : undefined
              "
              decorative
            />
            <h3 class="min-w-0 truncate" :title="col.label">
              {{ col.label }}
            </h3>
          </span>
          <button
            v-if="!readonly && col.defined"
            type="button"
            class="inline-flex size-8 shrink-0 items-center justify-center rounded-md text-muted-foreground hover:bg-hover hover:text-foreground focus-visible:shadow-focus focus-visible:outline-none"
            :aria-label="t('board.addTop', { name: col.label })"
            :title="t('board.addTop', { name: col.label })"
            @click="openAdd(col.key)"
          >
            <Plus class="size-4" aria-hidden="true" />
          </button>
          <span
            class="ds-caption text-fg-tertiary tabular-nums"
            :aria-label="t('board.count', { count: col.items.length })"
            >{{ col.items.length }}</span
          >
          <span class="flex-1" />
        </header>
        <ul class="flex min-h-12 flex-1 flex-col gap-2 px-2 pb-2">
          <li v-if="adding === col.key">
            <form
              :aria-label="t('tree.addIn', { name: col.label })"
              @submit.prevent="submitAdd(col.key)"
            >
              <input
                ref="addInput"
                v-model="draft"
                :aria-label="t('board.newTitle', { name: col.label })"
                :placeholder="t('board.newPlaceholder')"
                class="w-full rounded-md border bg-background px-2 py-1.5 text-sm"
                @keydown.esc.stop.prevent="adding = ''"
                @blur="!draft.trim() && (adding = '')"
              />
            </form>
          </li>
          <template v-for="{ row: item, index } in windowOf(col)" :key="item.id">
            <li
              v-if="sortable.indicatorAt(zoneOf(col.key), index)"
              aria-hidden="true"
              class="dnd-indicator h-0.5 rounded bg-brand"
            />
            <ItemContextMenu
              :entries="menuFor(item)"
              :label="t('item.actionsOf', { title: itemTitle(item) })"
              @select="(id) => emit('action', item, id)"
            >
              <li
                v-bind="sortable.itemProps(item.id, zoneOf(col.key))"
                :class="
                  cn(
                    'group/card group space-y-1.5 rounded-lg border border-line-subtle bg-surface p-2.5 text-sm shadow-xs sm:space-y-2 sm:p-3 hover:border-line-strong hover:shadow-sm focus-visible:shadow-focus focus-visible:outline-none',
                    selectedId === item.id && 'border-line-brand bg-selected',
                    canMove(item) && 'cursor-grab',
                  )
                "
                @click="emit('select', item.id)"
              >
                <div class="flex items-start gap-1">
                  <div
                    class="min-w-0 flex-1 font-medium break-words"
                    :style="item.depth ? { paddingLeft: `${item.depth * 16}px` } : undefined"
                  >
                    <span v-if="item.parentId" class="mr-1 text-xs text-muted-foreground">↳</span>
                    <PublicIdCopy v-if="item.publicId" :public-id="item.publicId" />
                    <RouterLink
                      v-if="linkFor(item)"
                      :to="linkFor(item)!"
                      data-no-drag
                      class="text-fg-brand hover:underline"
                      @click.stop
                    >
                      {{ itemTitle(item) }}
                    </RouterLink>
                    <ItemTitle
                      v-else
                      :title="itemTitle(item)"
                      :href="context?.hrefFor(item) ?? ''"
                      :readonly="!editable(item)"
                      :start="renamingId === item.id"
                      @done="emit('endEdit')"
                      @open="emit('select', item.id)"
                      @save="(value) => emit('rename', item, value)"
                    />
                  </div>
                  <span
                    v-if="attachmentCountFor(item.id)"
                    role="img"
                    class="inline-flex shrink-0 items-center gap-1 rounded bg-subtle px-1.5 py-0.5 text-xs text-fg-secondary"
                    :aria-label="attachmentCountLabel(item.id)"
                    :title="attachmentCountLabel(item.id)"
                  >
                    <Paperclip class="size-3" aria-hidden="true" />
                    {{ attachmentCountFor(item.id) }}
                  </span>
                  <ItemActionsMenu
                    :label="t('item.actionsOf', { title: itemTitle(item) })"
                    :entries="menuFor(item)"
                    class="-mt-1 -mr-1"
                    @select="(id) => emit('action', item, id)"
                  />
                </div>
                <ItemPullRequestBadges :item="item" compact />
                <ChecklistProgressBadge :item="item" />
                <p v-if="item.isParent" class="ds-caption text-fg-tertiary">
                  {{ t('board.hasSubitems') }}
                </p>
                <TagChips
                  v-if="tagsField"
                  :tags="
                    item.fields?.[tagsField.id]?.type === 'tags'
                      ? item.fields[tagsField.id]?.options
                      : []
                  "
                  :label="t('item.tagsOf', { title: itemTitle(item) })"
                />
                <dl v-if="customColumns().length" class="grid min-w-0 gap-1">
                  <div
                    v-for="field in customColumns()"
                    :key="field.id"
                    class="flex min-w-0 items-center justify-between gap-2 text-xs"
                  >
                    <dt class="min-w-0 truncate text-fg-tertiary" :title="field.name">
                      {{ field.name }}
                    </dt>
                    <dd class="min-w-0 max-w-[65%] text-right">
                      <FieldCell
                        :field="field"
                        :value="item.fields?.[field.id]"
                        :item-label="itemTitle(item)"
                        :readonly="!editable(item)"
                        @change="changeField(item, field, $event)"
                        @invalid="invalidField($event)"
                      />
                    </dd>
                  </div>
                </dl>
                <div
                  class="flex min-w-0 flex-wrap items-center gap-2 text-xs text-muted-foreground"
                >
                  <ItemTypeChip
                    v-if="columnIds?.includes('type') && itemType(item)"
                    :name="itemType(item)"
                  />
                  <ItemAssignees :assignees="item.assignees" class="ml-auto" />
                  <InlineDate
                    v-if="columnIds?.includes('dueAt')"
                    :model-value="itemDueAt(item)"
                    :label="t('item.dueDateOf', { title: itemTitle(item) })"
                    :readonly="!editable(item)"
                    :start="pickingDueId === item.id"
                    class="max-sm:min-w-0 max-sm:flex-1"
                    @done="emit('endEdit')"
                    @change="(day) => emit('dueDay', item, day)"
                  />
                </div>
              </li>
            </ItemContextMenu>
          </template>
          <li v-if="windowOf(col).length < col.items.length">
            <ShowMoreRows
              :shown="windowOf(col).length"
              :total="col.items.length"
              @more="showMore(col.key)"
            />
          </li>
          <li
            v-if="sortable.indicatorAt(zoneOf(col.key), col.items.length)"
            aria-hidden="true"
            class="dnd-indicator h-0.5 rounded bg-brand"
          />
          <li
            v-if="!col.items.length && !sortable.grabbed.value"
            class="grid min-h-16 place-items-center rounded-lg border border-dashed border-line-subtle px-2 text-center text-xs text-muted-foreground"
          >
            {{ t('common.noItems') }}
          </li>
        </ul>
      </section>
    </div>
    <p v-if="moveTargets.length && !readonly" class="text-xs text-muted-foreground">
      {{ t('board.dragHint') }}
    </p>
  </div>
</template>
