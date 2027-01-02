<script setup lang="ts">
import { computed } from 'vue'
import PublicIdCopy from '@/components/ds/PublicIdCopy.vue'
import ItemTypeChip from '@/components/views/lists/ItemTypeChip.vue'
import ItemPullRequestBadges from '@/components/views/lists/ItemPullRequestBadges.vue'
import ChecklistProgressBadge from '@/components/views/lists/ChecklistProgressBadge.vue'
import ItemAssignees from '@/components/views/lists/ItemAssignees.vue'
import TagChips from '@/components/ds/TagChips.vue'
import ItemActionsMenu from '@/components/menu/ItemActionsMenu.vue'
import ItemContextMenu from '@/components/menu/ItemContextMenu.vue'
import FieldCell from '@/components/views/lists/FieldCell.vue'
import InlineDate from '@/components/views/lists/InlineDate.vue'
import ItemTitle from '@/components/views/lists/ItemTitle.vue'
import StatusSelect from '@/components/views/lists/StatusSelect.vue'
import { useListContext } from '@/composables/useListContext'
import type { OrganizationField, OrganizationItem } from '@/lib/api'
import type { ViewSort } from '@/lib/listViews'
import { fieldIdOf, isFieldColumn } from '@/lib/customFields'
import { itemDueAt, itemStatus, itemTitle, itemType } from '@/lib/listViews'
import { sourceActionLabel, sourcePath, sourceUnavailableLabel } from '@/lib/sourceLinks'
import { euros } from '@/lib/utils'
import { ArrowDown, ArrowUp, ArrowUpDown, ListTree, Plus } from '@/components/icons'
import ShowMoreRows from '@/components/views/lists/ShowMoreRows.vue'
import { renderWindow, useRenderLimits } from '@/lib/renderWindow'
import { reportRendered } from '@/composables/useRenderedItems'
import { t } from '@/i18n'
import { compareText } from '@/i18n/format'

/** Table view: one row per item, one column per displayed property or field. */
const props = defineProps<{
  items: OrganizationItem[]
  /** Columns that are still valid (a field archived since the view was saved is ignored). */
  columns: string[]
  /** Columns requested by the view, archived ones included. */
  columnIds: string[]
  fieldById: Map<string, OrganizationField>
  columnLabel: (column: string) => string
  readonly: boolean
  /** Sorts of the view: the header of a sorted column says it (`aria-sort`). */
  sorts: ViewSort[]
  totals?: Record<string, { sumCents: number; averageCents: number; count: number }>
  groupTotals?: Record<
    string,
    Record<string, { sumCents: number; averageCents: number; count: number }>
  >
}>()
const emit = defineEmits<{ addField: []; sort: [column: string] }>()
const columnWidth = (column: string) => {
  const weight = (key: string) => (key === 'title' ? 2 : isFieldColumn(key) ? 1.25 : 1)
  const total = props.columns.reduce((sum, key) => sum + weight(key), 0)
  const fixedColumns =
    2.5 + (!props.columnIds.includes('title') && props.items.some((item) => item.sourceRef) ? 9 : 0)
  return `calc((100% - ${fixedColumns}rem) * ${weight(column) / total})`
}
const { limitOf, showMore } = useRenderLimits()
/** Mounted rows: a window, plus the row that is open or being renamed. */
const shownItems = computed(() =>
  renderWindow(
    props.items,
    limitOf('table'),
    (item) => item.id === selectedItemId.value || item.id === renamingId.value,
  ).map((entry) => entry.row),
)
const directionOf = (column: string) => props.sorts.find((sort) => sort.field === column)?.direction
const tagsField = computed(() =>
  [...props.fieldById.values()].find((field) => field.type === 'tags'),
)
const tagsColumnVisible = computed(() =>
  props.columns.some(
    (column) => isFieldColumn(column) && props.fieldById.get(fieldIdOf(column))?.type === 'tags',
  ),
)
const ariaSort = (column: string) =>
  ({ asc: 'ascending', desc: 'descending' })[directionOf(column) ?? ''] ?? 'none'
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
  pullRequestsFor,
  linkBadgeFor,
  reportRendered: report,
} = useListContext()
void [renamingId, pickingDueId]
reportRendered(report, 'table', () => shownItems.value.map((item) => item.id))
const hasPullRequestBadges = computed(() =>
  props.items.some((item) => {
    const links = linkBadgeFor?.(item)
    return (
      (pullRequestsFor?.(item) ?? []).length > 0 ||
      Boolean(links && (links.related || links.blockedBy || links.blocking))
    )
  }),
)
</script>

<template>
  <div class="overflow-x-auto rounded-xl border border-line-subtle bg-surface">
    <table class="w-full min-w-[32rem] table-fixed text-left text-sm">
      <thead class="bg-subtle">
        <tr>
          <th
            v-for="column in columns"
            :key="column"
            scope="col"
            :aria-sort="ariaSort(column)"
            :class="['ds-caption px-3 py-2 font-medium text-fg-secondary']"
            :style="{ width: columnWidth(column) }"
          >
            <button
              type="button"
              class="group/sort -mx-1 inline-flex max-w-full items-center gap-1 rounded px-1 py-0.5 hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
              :aria-label="t('table.sortBy', { column: columnLabel(column) })"
              @click="emit('sort', column)"
            >
              <span class="truncate">{{ columnLabel(column) }}</span>
              <component
                :is="
                  directionOf(column) === 'asc'
                    ? ArrowUp
                    : directionOf(column) === 'desc'
                      ? ArrowDown
                      : ArrowUpDown
                "
                :class="[
                  'size-3 shrink-0',
                  directionOf(column) ? 'text-fg-brand' : 'text-ic-disabled',
                ]"
                aria-hidden="true"
              />
            </button>
          </th>
          <th
            v-if="!columnIds.includes('title') && hasPullRequestBadges"
            scope="col"
            class="w-36 px-3 py-2"
          >
            {{ t('table.linksAndPullRequests') }}
          </th>
          <th
            v-if="!columnIds.includes('title') && items.some((item) => item.sourceRef)"
            scope="col"
            class="w-36 px-3 py-2"
          >
            {{ t('table.source') }}
          </th>
          <th scope="col" class="w-10 px-2 py-2">
            <button
              v-if="!readonly"
              type="button"
              class="rounded p-1 hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
              :aria-label="t('field.add')"
              :title="t('field.add')"
              @click="emit('addField')"
            >
              <Plus class="size-4" aria-hidden="true" />
            </button>
            <span v-else class="sr-only">{{ t('common.actions') }}</span>
          </th>
        </tr>
      </thead>
      <tbody>
        <ItemContextMenu
          v-for="item in shownItems"
          :key="item.id"
          :entries="menuFor(item)"
          :label="t('item.actionsOf', { title: itemTitle(item) })"
          @select="(id) => runMenu(item, id)"
        >
          <tr
            class="group cursor-pointer border-t border-line-subtle hover:bg-hover"
            :class="selectedItemId === item.id && 'bg-selected'"
            @click="open(item)"
          >
            <td
              v-for="column in columns"
              :key="column"
              class="px-3 py-2"
              :style="
                column === 'title' && item.depth
                  ? { paddingLeft: `${12 + item.depth * 16}px` }
                  : undefined
              "
            >
              <FieldCell
                v-if="isFieldColumn(column)"
                :field="fieldById.get(fieldIdOf(column))!"
                :value="item.fields?.[fieldIdOf(column)]"
                :item-label="itemTitle(item)"
                :readonly="!editable(item)"
                @change="(value) => changeField(item, fieldById.get(fieldIdOf(column))!, value)"
                @invalid="invalidField($event)"
              />
              <template v-else-if="column === 'title'">
                <div class="flex min-w-0 items-center gap-2">
                  <div class="min-w-0">
                    <PublicIdCopy v-if="item.publicId" :public-id="item.publicId" />
                    <RouterLink
                      v-if="sourcePath(item)"
                      :to="sourcePath(item)!"
                      class="text-fg-brand hover:underline"
                      @click.stop
                    >
                      {{ itemTitle(item) }}
                    </RouterLink>
                    <ItemTitle
                      v-else
                      :title="itemTitle(item)"
                      :href="hrefFor(item)"
                      :readonly="!editable(item)"
                      :start="renamingId === item.id"
                      @done="endEdit"
                      @open="open(item)"
                      @save="(value) => rename(item, value)"
                    />
                    <span
                      v-if="item.sourceRef && !sourcePath(item)"
                      class="ds-caption ml-2 text-fg-tertiary"
                      role="status"
                    >
                      {{ sourceUnavailableLabel(item) }}
                    </span>
                  </div>
                  <span
                    v-if="item.isParent"
                    role="img"
                    class="shrink-0 text-ic-secondary"
                    :aria-label="t('board.hasSubitems')"
                    :title="t('board.hasSubitems')"
                  >
                    <ListTree class="size-4" aria-hidden="true" />
                  </span>
                </div>
                <TagChips
                  v-if="tagsField && !tagsColumnVisible"
                  :tags="
                    item.fields?.[tagsField.id]?.type === 'tags'
                      ? item.fields[tagsField.id]?.options
                      : []
                  "
                  :label="t('item.tagsOf', { title: itemTitle(item) })"
                />
                <ItemPullRequestBadges :item="item" compact />
                <ChecklistProgressBadge :item="item" />
              </template>
              <template v-else-if="column === 'status'">
                <StatusSelect
                  v-if="editable(item)"
                  :model-value="item.status"
                  :statuses="statuses"
                  :label="t('item.statusOf', { title: itemTitle(item) })"
                  @change="(status) => setStatus(item, status)"
                />
                <template v-else>{{ itemStatus(item) }}</template>
              </template>
              <template v-else-if="column === 'type'">
                <ItemTypeChip v-if="itemType(item)" :name="itemType(item)" />
                <span v-else class="text-fg-tertiary">—</span>
              </template>
              <template v-else-if="column === 'assignees'">
                <ItemAssignees v-if="item.assignees?.length" :assignees="item.assignees" />
                <span v-else class="text-fg-tertiary">—</span>
              </template>
              <InlineDate
                v-else
                :model-value="itemDueAt(item)"
                :label="t('item.dueDateOf', { title: itemTitle(item) })"
                :readonly="!editable(item)"
                :start="pickingDueId === item.id"
                @done="endEdit"
                @change="(day) => setDueDay(item, day)"
              />
            </td>
            <td v-if="!columnIds.includes('title') && hasPullRequestBadges" class="px-3 py-2">
              <ItemPullRequestBadges :item="item" compact />
            </td>
            <td v-if="!columnIds.includes('title') && item.sourceRef" class="px-3 py-2">
              <RouterLink
                v-if="sourcePath(item)"
                :to="sourcePath(item)!"
                class="text-fg-brand hover:underline"
                @click.stop
                >{{ sourceActionLabel(item) }}</RouterLink
              >
              <span v-else role="status" class="text-xs text-muted-foreground">
                {{ sourceUnavailableLabel(item) }}
              </span>
            </td>
            <td class="px-2 py-2">
              <ItemActionsMenu
                :label="t('item.actionsOf', { title: itemTitle(item) })"
                :entries="menuFor(item)"
                @select="(id) => runMenu(item, id)"
              />
            </td>
          </tr>
        </ItemContextMenu>
        <tr v-if="shownItems.length < items.length" class="border-t border-line-subtle">
          <td :colspan="columns.length + 3" class="px-1 py-1">
            <ShowMoreRows
              :shown="shownItems.length"
              :total="items.length"
              @more="showMore('table')"
            />
          </td>
        </tr>
      </tbody>
      <tfoot v-if="totals && columns.some((column) => totals[column])">
        <tr class="border-t-2 border-line-subtle bg-subtle font-medium">
          <td v-for="column in columns" :key="column" class="px-3 py-2">
            <template v-if="column === 'title'">{{ t('table.totals') }}</template>
            <template v-else-if="totals[column]">
              <span class="block text-right tabular-nums">
                {{ euros(totals[column]!.sumCents) }}
              </span>
              <span class="block text-right text-xs text-fg-tertiary">
                {{ t('table.average', { amount: euros(totals[column]!.averageCents) }) }}
              </span>
            </template>
          </td>
          <td v-if="!columnIds.includes('title') && hasPullRequestBadges" />
          <td v-if="!columnIds.includes('title') && items.some((item) => item.sourceRef)" />
          <td />
        </tr>
        <tr
          v-for="[group, values] in Object.entries(groupTotals ?? {}).sort(([left], [right]) =>
            compareText(left, right),
          )"
          :key="group"
          class="border-t border-line-subtle text-fg-secondary"
        >
          <td v-for="(column, index) in columns" :key="column" class="px-3 py-2">
            <template v-if="index === 0">{{ t('table.group', { name: group }) }}</template>
            <span v-else-if="values[column]" class="block text-right tabular-nums">
              {{ euros(values[column]!.sumCents) }}
            </span>
          </td>
          <td v-if="!columnIds.includes('title') && hasPullRequestBadges" />
          <td v-if="!columnIds.includes('title') && items.some((item) => item.sourceRef)" />
          <td />
        </tr>
      </tfoot>
    </table>
  </div>
</template>
