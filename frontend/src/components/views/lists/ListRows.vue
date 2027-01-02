<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onScopeDispose, ref, watch } from 'vue'
import { ChevronDown, ChevronRight, CornerDownRight, Paperclip, Plus } from '@/components/icons'
import CountBadge from '@/components/ds/CountBadge.vue'
import TagChips from '@/components/ds/TagChips.vue'
import Collapse from '@/components/ui/Collapse.vue'
import StatusIcon from '@/components/ds/StatusIcon.vue'
import PublicIdCopy from '@/components/ds/PublicIdCopy.vue'
import ItemTypeChip from '@/components/views/lists/ItemTypeChip.vue'
import ItemPullRequestBadges from '@/components/views/lists/ItemPullRequestBadges.vue'
import ChecklistProgressBadge from '@/components/views/lists/ChecklistProgressBadge.vue'
import ItemAssignees from '@/components/views/lists/ItemAssignees.vue'
import ItemActionsMenu from '@/components/menu/ItemActionsMenu.vue'
import ItemContextMenu from '@/components/menu/ItemContextMenu.vue'
import FieldCell from '@/components/views/lists/FieldCell.vue'
import InlineDate from '@/components/views/lists/InlineDate.vue'
import ItemTitle from '@/components/views/lists/ItemTitle.vue'
import StatusSelect from '@/components/views/lists/StatusSelect.vue'
import ShowMoreRows from '@/components/views/lists/ShowMoreRows.vue'
import { renderWindow, useRenderLimits } from '@/lib/renderWindow'
import { reportRendered } from '@/composables/useRenderedItems'
import { fieldLabel } from '@/lib/customFields'
import { useFlip } from '@/composables/useFlip'
import { useListContext } from '@/composables/useListContext'
import type { useSortable } from '@/composables/useSortable'
import type { OrganizationField, OrganizationItem } from '@/lib/api'
import { arrangeRows } from '@/lib/itemRows'
import {
  itemDueAt,
  itemStatus,
  itemTitle,
  itemType,
  type ChildrenMode,
  type ItemGroup,
} from '@/lib/listViews'
import { statusKind } from '@/lib/statusKind'
import { sourcePath, sourceUnavailableLabel } from '@/lib/sourceLinks'
import { toneOf } from '@/lib/tones'
import { cn } from '@/lib/utils'
import { euros } from '@/lib/utils'
import { groupZone } from '@/lib/zones'
import { t } from '@/i18n'
import { compareText } from '@/i18n/format'

/**
 * List view: one row per item, grouped (status, type…), foldable, with the hierarchy (separate
 * rows, grouped below the parent or foldable tree), multiple selection, inline addition, drag and
 * drop and its keyboard alternative.
 */
const props = defineProps<{
  groups: ItemGroup[]
  attachmentCounts?: Record<string, number>
  /** All the items of the list: used to count the children and name the parents. */
  all: OrganizationItem[]
  sortable: ReturnType<typeof useSortable>
  columnIds: string[]
  density: string
  groupBy: string
  childrenMode: ChildrenMode
  fieldColumns: OrganizationField[]
  tagField?: OrganizationField
  emptyMessage: string
  selected: ReadonlySet<string>
  /** Can an item be added inline in a group? False for a projection list. */
  canAdd: boolean
  amountColumnIds?: string[]
  totals?: Record<string, { sumCents: number; averageCents: number; count: number }>
  groupTotals?: Record<
    string,
    Record<string, { sumCents: number; averageCents: number; count: number }>
  >
}>()
const attachmentCountFor = (id: string) => props.attachmentCounts?.[id] ?? 0
const attachmentCountLabel = (id: string) => {
  const count = attachmentCountFor(id)
  return t('board.attachments', { count })
}
const emit = defineEmits<{
  select: [id: string, range: boolean]
  add: [groupKey: string, title: string]
}>()
const {
  editable,
  statuses,
  selectedItemId,
  renamingId,
  pickingDueId,
  endEdit,
  open,
  hrefFor,
  rename,
  setStatus,
  setDueDay,
  changeField,
  invalidField,
  menuFor,
  runMenu,
  reportRendered: report,
} = useListContext()
void [renamingId, pickingDueId]

const root = ref<HTMLElement | null>(null)
useFlip(root)
const collapsedGroups = ref<Set<string>>(new Set())
const expandedEmptyGroups = ref<Set<string>>(new Set())
const collapsedItems = ref<Set<string>>(new Set())
const adding = ref('')
const draft = ref('')

const { limitOf, showMore } = useRenderLimits()
/** Groups that are folding: their rows stay mounted during the animation. */
const closing = ref<Set<string>>(new Set())
const CLOSE_ANIMATION_MS = 260
const closeTimers = new Set<ReturnType<typeof setTimeout>>()
onScopeDispose(() => closeTimers.forEach(clearTimeout))
const sections = computed(() =>
  props.groups.map((group) => {
    const rows = arrangeRows(group.items, props.all, props.childrenMode, collapsedItems.value)
    // A folded group mounts no row; a long group only mounts a window of them. The item that is
    // open, selected or being renamed stays mounted wherever it is.
    const open = group.items.length
      ? !collapsedGroups.value.has(group.key)
      : expandedEmptyGroups.value.has(group.key)
    return {
      ...group,
      rows,
      shown:
        open || closing.value.has(group.key)
          ? renderWindow(
              rows,
              limitOf(group.key),
              (row) =>
                row.item.id === selectedItemId.value ||
                row.item.id === renamingId.value ||
                props.selected.has(row.item.id),
            )
          : [],
      // Groups without items stay reachable through their header, but their message and their add
      // button do not push the data below the fold. They can still be opened explicitly to add to
      // an empty group.
      open,
    }
  }),
)
reportRendered(report, 'rows', () =>
  sections.value.flatMap((section) => section.shown.map((entry) => entry.row.item.id)),
)
const compact = computed(() => props.density === 'compact')
const customColumns = computed(() => props.fieldColumns.filter((field) => field.type !== 'tags'))
const tagsField = computed(() => props.tagField)
const anySelected = computed(() => props.selected.size > 0)
// The before/after indicators only make sense when the rows follow the order of the list; in the
// other modes (tree, children below their parent) the whole row stays a “child” target.
const reorderable = computed(
  () => props.childrenMode === 'separate' || props.childrenMode === 'roots',
)

/** Hovering a folded parent during a drag: it unfolds after this delay (ms). */
const EXPAND_ON_HOVER_MS = 500
let expandTimer: ReturnType<typeof setTimeout> | undefined
watch(
  () => props.sortable.grabbed.value?.target,
  (target) => {
    clearTimeout(expandTimer)
    if (!target || props.childrenMode !== 'tree' || !collapsedItems.value.has(target)) return
    expandTimer = setTimeout(() => {
      const next = new Set(collapsedItems.value)
      next.delete(target)
      collapsedItems.value = next
    }, EXPAND_ON_HOVER_MS)
  },
)
onBeforeUnmount(() => clearTimeout(expandTimer))

/** Indentation (px) of the future child: below the title of the target row, one level down. */
const childIndent = (depth: number) => 40 + (depth + 1) * 20

function toggle(set: Set<string>, key: string) {
  const next = new Set(set)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  return next
}
function toggleGroup(key: string, hasItems: boolean) {
  if (hasItems) {
    const collapsing = !collapsedGroups.value.has(key)
    collapsedGroups.value = toggle(collapsedGroups.value, key)
    if (collapsing) {
      closing.value = new Set(closing.value).add(key)
      const timer = setTimeout(() => {
        closeTimers.delete(timer)
        const next = new Set(closing.value)
        next.delete(key)
        closing.value = next
      }, CLOSE_ANIMATION_MS)
      closeTimers.add(timer)
    }
    return
  }
  expandedEmptyGroups.value = toggle(expandedEmptyGroups.value, key)
}
const kindOf = (item: OrganizationItem) => statusKind(statuses.value, item.status)
const toneFor = (item: OrganizationItem) =>
  toneOf(statuses.value.find((status) => status.name === item.status)?.color)

/** Group header: tinted pill of the status (or neutral for another grouping). */
const groupStatus = (label: string) =>
  props.groupBy === 'status' ? statuses.value.find((status) => status.name === label) : undefined
// Quiet group headers: the shape of the icon and the label carry the status, not a tinted block.
const groupPill = () => 'text-fg-secondary'
const groupKind = (label: string) => statusKind(statuses.value, label)
const groupTone = (label: string) =>
  toneOf(statuses.value.find((status) => status.name === label)?.color)

async function openAdd(key: string) {
  adding.value = key
  draft.value = ''
  await nextTick()
  document.querySelector<HTMLInputElement>('input[data-add-input]')?.focus()
}
function submitAdd(key: string) {
  const title = draft.value.trim()
  if (!title) return
  emit('add', key, title)
  draft.value = ''
}
</script>

<template>
  <div ref="root" class="space-y-4">
    <p class="sr-only" role="status" aria-live="assertive">
      {{ sortable.announcement.value }}
    </p>
    <section
      v-for="section in sections"
      :key="section.key"
      v-bind="sortable.zoneProps(groupZone(section.key))"
      class="pb-3"
    >
      <h4 v-if="groupBy" class="ds-body-sm-strong flex items-center gap-1 pt-1">
        <button
          type="button"
          class="flex min-w-0 items-center gap-1.5 rounded-md py-1 pr-1 hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
          :aria-expanded="section.open"
          @click="toggleGroup(section.key, section.items.length > 0)"
        >
          <component
            :is="section.open ? ChevronDown : ChevronRight"
            class="size-4 shrink-0 text-ic-secondary"
            aria-hidden="true"
          />
          <span
            :class="
              cn(
                'ds-caption inline-flex h-6 min-w-0 items-center gap-1.5 rounded-md px-2 font-semibold tracking-wide uppercase',
                groupPill(),
              )
            "
          >
            <StatusIcon
              v-if="groupBy === 'status'"
              :kind="groupKind(section.label)"
              :tone="groupTone(section.label)"
              class="size-3.5"
              decorative
            />
            <span class="truncate" :title="section.label">{{ section.label }}</span>
          </span>
          <span class="ds-caption text-fg-tertiary tabular-nums" aria-hidden="true">{{
            section.items.length
          }}</span>
        </button>
      </h4>
      <!-- Column headers, aligned with the cells of the rows (desktop). -->
      <div
        v-show="section.open && section.rows.length"
        aria-hidden="true"
        class="ds-caption hidden items-center gap-x-2 border-b border-line-subtle px-2 pb-1 text-fg-tertiary sm:flex"
      >
        <span class="size-4 shrink-0" />
        <span class="min-w-0 flex-1">{{ t('common.name') }}</span>
        <span v-if="columnIds.includes('type')" class="w-28 shrink-0">{{ t('common.type') }}</span>
        <span v-if="columnIds.includes('status')" class="w-36 shrink-0 lg:w-48">{{
          t('common.status')
        }}</span>
        <span v-if="columnIds.includes('dueAt')" class="w-32 shrink-0">{{
          t('item.dueDate')
        }}</span>
        <span
          v-for="field in fieldColumns"
          :key="field.id"
          class="hidden w-40 shrink-0 truncate md:block"
          >{{ fieldLabel(field) }}</span
        >
        <span class="w-8 shrink-0" />
      </div>
      <Collapse>
        <ul v-show="section.open">
          <template v-for="{ row, index } in section.shown" :key="row.item.id">
            <li
              v-if="reorderable && sortable.indicatorAt(groupZone(section.key), index)"
              aria-hidden="true"
              class="dnd-indicator h-0.5 rounded bg-brand"
            />
            <ItemContextMenu
              :entries="menuFor(row.item)"
              :label="t('item.actionsOf', { title: itemTitle(row.item) })"
              @select="(id) => runMenu(row.item, id)"
            >
              <li
                v-bind="sortable.itemProps(row.item.id, groupZone(section.key))"
                :class="
                  cn(
                    'group/card group relative flex flex-wrap items-center gap-x-2 gap-y-1 border-b border-line-subtle bg-surface px-2 text-sm hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none sm:flex-nowrap',
                    compact ? 'min-h-11 py-0.5 sm:min-h-8' : 'min-h-11 py-1 sm:min-h-9',
                    selectedItemId === row.item.id &&
                      'bg-selected shadow-[inset_2px_0_0_var(--color-border-brand)]',
                    selected.has(row.item.id) && 'bg-selected',
                    sortable.isChildTarget(row.item.id) &&
                      'bg-selected shadow-[inset_0_0_0_2px_var(--color-border-brand)]',
                  )
                "
                :aria-selected="selected.has(row.item.id) || undefined"
                @click="open(row.item)"
              >
                <span
                  v-if="sortable.isChildTarget(row.item.id)"
                  aria-hidden="true"
                  data-testid="child-drop-preview"
                  class="pointer-events-none absolute right-2 bottom-0 flex h-0.5 items-center bg-brand"
                  :style="{ left: `${childIndent(row.depth)}px` }"
                >
                  <span
                    class="ds-caption absolute right-0 bottom-0.5 rounded bg-brand px-1.5 text-fg-on-brand"
                    >{{ t('rows.subitem') }}</span
                  >
                </span>
                <input
                  v-if="editable(row.item)"
                  type="checkbox"
                  data-no-drag
                  :checked="selected.has(row.item.id)"
                  :aria-label="t('rows.select', { title: itemTitle(row.item) })"
                  :class="
                    cn(
                      'size-4 shrink-0 cursor-pointer',
                      !anySelected &&
                        'pointer-fine:opacity-0 pointer-fine:group-hover:opacity-100 pointer-fine:focus-visible:opacity-100',
                    )
                  "
                  @click.stop="emit('select', row.item.id, ($event as MouseEvent).shiftKey)"
                />
                <span v-else class="size-4 shrink-0" aria-hidden="true" />

                <span
                  class="flex min-w-0 flex-[1_1_8rem] items-center gap-2 sm:flex-1"
                  :style="row.depth ? { paddingLeft: `${row.depth * 20}px` } : undefined"
                >
                  <button
                    v-if="row.expanded !== null"
                    type="button"
                    data-no-drag
                    class="grid size-11 shrink-0 place-items-center rounded text-ic-secondary hover:bg-pressed focus-visible:shadow-focus focus-visible:outline-none sm:size-5"
                    :aria-expanded="row.expanded"
                    :aria-label="
                      row.expanded
                        ? t('rows.collapseSubitems', { title: itemTitle(row.item) })
                        : t('rows.expandSubitems', { title: itemTitle(row.item) })
                    "
                    @click.stop="collapsedItems = toggle(collapsedItems, row.item.id)"
                  >
                    <component
                      :is="row.expanded ? ChevronDown : ChevronRight"
                      class="size-4"
                      aria-hidden="true"
                    />
                  </button>
                  <CornerDownRight
                    v-else-if="row.item.parentId && row.depth > 0"
                    class="size-3.5 shrink-0 text-ic-secondary"
                    aria-hidden="true"
                  />
                  <StatusIcon :kind="kindOf(row.item)" :tone="toneFor(row.item)" decorative />
                  <div class="min-w-0 flex-1">
                    <span class="block min-w-0 font-medium">
                      <PublicIdCopy v-if="row.item.publicId" :public-id="row.item.publicId" />
                      <RouterLink
                        v-if="sourcePath(row.item)"
                        :to="sourcePath(row.item)!"
                        data-no-drag
                        class="text-fg-brand hover:underline"
                        @click.stop
                      >
                        {{ itemTitle(row.item) }}
                      </RouterLink>
                      <ItemTitle
                        v-else
                        :title="itemTitle(row.item)"
                        :href="hrefFor(row.item)"
                        :readonly="!editable(row.item)"
                        :start="renamingId === row.item.id"
                        @done="endEdit"
                        @open="open(row.item)"
                        @save="(value) => rename(row.item, value)"
                      />
                      <span
                        v-if="row.item.sourceRef && !sourcePath(row.item)"
                        class="ds-caption ml-2 text-fg-tertiary"
                        role="status"
                      >
                        {{ sourceUnavailableLabel(row.item) }}
                      </span>
                    </span>
                    <ItemPullRequestBadges :item="row.item" compact />
                    <ChecklistProgressBadge :item="row.item" />
                    <span
                      v-if="row.parentTitle"
                      class="ds-caption block truncate text-fg-tertiary"
                      :title="t('rows.subitemOf', { title: row.parentTitle })"
                      >↳ {{ row.parentTitle }}</span
                    >
                    <TagChips
                      v-if="tagsField"
                      :tags="
                        row.item.fields?.[tagsField.id]?.type === 'tags'
                          ? row.item.fields[tagsField.id]?.options
                          : []
                      "
                      :label="t('item.tagsOf', { title: itemTitle(row.item) })"
                    />
                  </div>
                  <CountBadge
                    v-if="row.childCount"
                    :count="row.childCount"
                    :aria-label="t('rows.subitemCount', { count: row.childCount })"
                    :title="t('rows.subitemCount', { count: row.childCount })"
                  />
                  <span
                    v-if="attachmentCountFor(row.item.id)"
                    role="img"
                    class="inline-flex shrink-0 items-center gap-1 rounded bg-subtle px-1.5 py-0.5 text-xs text-fg-secondary"
                    :aria-label="attachmentCountLabel(row.item.id)"
                    :title="attachmentCountLabel(row.item.id)"
                  >
                    <Paperclip class="size-3" aria-hidden="true" />
                    {{ attachmentCountFor(row.item.id) }}
                  </span>
                </span>

                <ItemAssignees :assignees="row.item.assignees" class="shrink-0" />
                <ItemTypeChip
                  v-if="columnIds.includes('type') && itemType(row.item)"
                  :name="itemType(row.item)"
                  class="hidden w-28 shrink-0 sm:inline-flex"
                />
                <span
                  v-else-if="columnIds.includes('type')"
                  class="hidden w-28 shrink-0 sm:block"
                  aria-hidden="true"
                />
                <span
                  v-if="columnIds.includes('status')"
                  class="shrink-0 max-sm:order-2 max-sm:max-w-44 sm:w-36 lg:w-48"
                >
                  <StatusSelect
                    v-if="editable(row.item)"
                    :model-value="row.item.status"
                    :statuses="statuses"
                    :label="t('item.statusOf', { title: itemTitle(row.item) })"
                    class="max-sm:order-2"
                    @change="(status) => setStatus(row.item, status)"
                  />
                  <span v-else class="ds-caption text-fg-tertiary">{{
                    itemStatus(row.item) || t('status.none')
                  }}</span>
                </span>
                <span
                  v-if="columnIds.includes('dueAt')"
                  class="shrink-0 max-sm:order-2 max-sm:min-w-32 max-sm:flex-1 sm:w-32"
                >
                  <InlineDate
                    :model-value="itemDueAt(row.item)"
                    :label="t('item.dueDateOf', { title: itemTitle(row.item) })"
                    :readonly="!editable(row.item)"
                    :start="pickingDueId === row.item.id"
                    @done="endEdit"
                    @change="(day) => setDueDay(row.item, day)"
                  />
                </span>
                <span
                  v-for="field in customColumns"
                  :key="field.id"
                  class="hidden w-40 min-w-0 shrink-0 items-center gap-1 text-xs text-fg-tertiary md:flex"
                >
                  <span class="sr-only">{{ field.name }}:</span>
                  <FieldCell
                    :field="field"
                    :value="row.item.fields?.[field.id]"
                    :item-label="itemTitle(row.item)"
                    :readonly="!editable(row.item)"
                    @change="(value) => changeField(row.item, field, value)"
                    @invalid="invalidField($event)"
                  />
                </span>
                <ItemActionsMenu
                  :label="t('item.actionsOf', { title: itemTitle(row.item) })"
                  :entries="menuFor(row.item)"
                  class="ml-auto shrink-0 sm:ml-0"
                  @select="(id) => runMenu(row.item, id)"
                />
              </li>
            </ItemContextMenu>
          </template>
          <li v-if="section.open && section.shown.length < section.rows.length" class="px-1 pt-0.5">
            <ShowMoreRows
              :shown="section.shown.length"
              :total="section.rows.length"
              @more="showMore(section.key)"
            />
          </li>
          <li
            v-if="reorderable && sortable.indicatorAt(groupZone(section.key), section.rows.length)"
            aria-hidden="true"
            class="dnd-indicator h-0.5 rounded bg-brand"
          />
          <li
            v-if="!section.rows.length && !sortable.grabbed.value"
            class="ds-body-sm px-2 py-1 text-fg-tertiary"
          >
            {{ emptyMessage }}
          </li>
          <li v-if="canAdd" class="px-1 pt-0.5">
            <form
              v-if="adding === section.key"
              :aria-label="t('tree.addIn', { name: section.label || t('hierarchy.theList') })"
              @submit.prevent="submitAdd(section.key)"
            >
              <input
                v-model="draft"
                :aria-label="t('board.newTitle', { name: section.label || t('hierarchy.theList') })"
                :placeholder="t('board.newPlaceholder')"
                data-add-input
                class="ds-body-sm h-8 w-full rounded-md border border-line-input bg-surface px-2 focus-visible:shadow-focus focus-visible:outline-none"
                @keydown.esc.stop.prevent="adding = ''"
                @blur="!draft.trim() && (adding = '')"
              />
            </form>
            <button
              v-else
              type="button"
              class="ds-body-sm flex items-center gap-1.5 rounded-md px-2 py-1 text-fg-tertiary hover:bg-hover hover:text-foreground focus-visible:shadow-focus focus-visible:outline-none"
              :aria-label="t('tree.addIn', { name: section.label || t('hierarchy.theList') })"
              @click="openAdd(section.key)"
            >
              <Plus class="size-4" aria-hidden="true" />{{ t('common.add') }}
            </button>
          </li>
        </ul>
      </Collapse>
    </section>
    <footer
      v-if="amountColumnIds?.length && totals"
      class="rounded-lg border border-line-subtle bg-subtle px-3 py-2"
      :aria-label="t('rows.financialTotals')"
    >
      <p class="ds-body-sm-strong">{{ t('rows.totals') }}</p>
      <div class="mt-1 flex flex-wrap gap-x-6 gap-y-1">
        <span v-for="column in amountColumnIds" :key="column" class="tabular-nums">
          {{
            t('common.labelValue', {
              label: fieldLabel(fieldColumns.find((field) => `field:${field.id}` === column)!),
              value: euros(totals[column]?.sumCents ?? 0),
            })
          }}
          <span class="text-fg-tertiary">
            {{ t('rows.averageShort', { amount: euros(totals[column]?.averageCents ?? 0) }) }}
          </span>
        </span>
      </div>
      <div
        v-for="[group, values] in Object.entries(groupTotals ?? {}).sort(([left], [right]) =>
          compareText(left, right),
        )"
        :key="group"
        class="mt-1 flex flex-wrap gap-x-6 gap-y-1 text-sm text-fg-secondary"
      >
        <span v-for="column in amountColumnIds" :key="column" class="tabular-nums">
          {{
            t('rows.groupAmount', {
              group,
              label: fieldLabel(fieldColumns.find((field) => `field:${field.id}` === column)!),
              amount: euros(values[column]?.sumCents ?? 0),
            })
          }}
        </span>
      </div>
    </footer>
  </div>
</template>
