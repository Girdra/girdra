<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onScopeDispose, ref, watch } from 'vue'
import { ChevronDown, ChevronRight, CornerDownRight, Paperclip, Plus } from '@lucide/vue'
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
import InlineText from '@/components/views/lists/InlineText.vue'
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
import { SOFT_TONE, toneOf } from '@/lib/tones'
import { cn } from '@/lib/utils'
import { euros } from '@/lib/utils'
import { groupZone } from '@/lib/zones'

/**
 * Vue Liste : une ligne par élément, groupée (statut, type…), repliable, avec la hiérarchie
 * (lignes séparées, groupées sous le parent ou arbre repliable), la sélection multiple, l'ajout
 * en ligne, le glisser-déposer et son alternative au clavier.
 */
const props = defineProps<{
  groups: ItemGroup[]
  attachmentCounts?: Record<string, number>
  /** Tous les éléments de la liste : sert à compter les enfants et à nommer les parents. */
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
  /** Peut-on ajouter un élément en ligne dans un groupe ? Faux pour une liste de projection. */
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
  return `${count} pièce${count > 1 ? 's' : ''} jointe${count > 1 ? 's' : ''}`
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
/** Groupes en train de se replier : leurs lignes restent montées le temps de l'animation. */
const closing = ref<Set<string>>(new Set())
const CLOSE_ANIMATION_MS = 260
const closeTimers = new Set<ReturnType<typeof setTimeout>>()
onScopeDispose(() => closeTimers.forEach(clearTimeout))
const sections = computed(() =>
  props.groups.map((group) => {
    const rows = arrangeRows(group.items, props.all, props.childrenMode, collapsedItems.value)
    // Un groupe replié ne monte aucune ligne ; un long groupe n'en monte qu'une fenêtre. L'élément
    // ouvert, sélectionné ou en cours de renommage reste monté où qu'il soit.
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
      // Les groupes sans élément restent accessibles par leur en-tête, mais leur
      // message et leur bouton d'ajout ne poussent pas les données sous la ligne
      // de flottaison. Une ouverture explicite reste possible pour ajouter dans
      // un groupe vide.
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
// Les indicateurs avant/après n'ont de sens que lorsque les lignes suivent l'ordre de la liste ;
// dans les autres modes (arbre, enfants sous leur parent) la ligne entière reste une cible « enfant ».
const reorderable = computed(
  () => props.childrenMode === 'separate' || props.childrenMode === 'roots',
)

/** Survol d'un parent replié pendant un glissement : il se déplie après ce délai (ms). */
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

/** Retrait (px) du futur enfant : sous le titre de la ligne cible, un niveau plus bas. */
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
const kindOf = (item: OrganizationItem) =>
  statusKind(
    statuses.value.find((status) => status.name === item.status)?.group ?? 'unknown',
    item.status,
  )
const toneFor = (item: OrganizationItem) =>
  toneOf(statuses.value.find((status) => status.name === item.status)?.color)

/** En-tête de groupe façon ClickUp : pastille teintée du statut (ou neutre pour un autre regroupement). */
const groupStatus = (label: string) =>
  props.groupBy === 'status' ? statuses.value.find((status) => status.name === label) : undefined
const groupPill = (label: string) => SOFT_TONE[toneOf(groupStatus(label)?.color) ?? 'slate']
const groupKind = (label: string) => statusKind(groupStatus(label)?.group ?? 'unknown', label)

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
                groupPill(section.label),
              )
            "
          >
            <StatusIcon
              v-if="groupBy === 'status'"
              :kind="groupKind(section.label)"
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
      <!-- En-têtes de colonnes, alignés sur les cellules des lignes (bureau). -->
      <div
        v-show="section.open && section.rows.length"
        aria-hidden="true"
        class="ds-caption hidden items-center gap-x-2 border-b border-line-subtle px-2 pb-1 text-fg-tertiary sm:flex"
      >
        <span class="size-4 shrink-0" />
        <span class="min-w-0 flex-1">Nom</span>
        <span v-if="columnIds.includes('type')" class="w-28 shrink-0">Type</span>
        <span v-if="columnIds.includes('status')" class="w-36 shrink-0">Statut</span>
        <span v-if="columnIds.includes('dueAt')" class="w-32 shrink-0">Échéance</span>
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
              :label="`Actions de ${itemTitle(row.item)}`"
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
                    >↳ Sous-élément</span
                  >
                </span>
                <input
                  v-if="editable(row.item)"
                  type="checkbox"
                  data-no-drag
                  :checked="selected.has(row.item.id)"
                  :aria-label="`Sélectionner ${itemTitle(row.item)}`"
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
                    :aria-label="`${row.expanded ? 'Replier' : 'Déplier'} les sous-éléments de ${itemTitle(row.item)}`"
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
                      <InlineText
                        v-else
                        :model-value="itemTitle(row.item)"
                        :label="`Titre de ${itemTitle(row.item)}`"
                        :readonly="!editable(row.item)"
                        :start="renamingId === row.item.id"
                        @done="endEdit"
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
                      :title="`Sous-élément de ${row.parentTitle}`"
                      >↳ {{ row.parentTitle }}</span
                    >
                    <TagChips
                      v-if="tagsField"
                      :tags="
                        row.item.fields?.[tagsField.id]?.type === 'tags'
                          ? row.item.fields[tagsField.id]?.options
                          : []
                      "
                      :label="`Tags de ${itemTitle(row.item)}`"
                    />
                  </div>
                  <CountBadge
                    v-if="row.childCount"
                    :count="row.childCount"
                    :aria-label="`${row.childCount} sous-élément${row.childCount > 1 ? 's' : ''}`"
                    :title="`${row.childCount} sous-élément${row.childCount > 1 ? 's' : ''}`"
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
                <span v-if="columnIds.includes('status')" class="shrink-0 max-sm:order-2 sm:w-36">
                  <StatusSelect
                    v-if="editable(row.item)"
                    :model-value="row.item.status"
                    :statuses="statuses"
                    :label="`Statut de ${itemTitle(row.item)}`"
                    class="max-sm:order-2"
                    @change="(status) => setStatus(row.item, status)"
                  />
                  <span v-else class="ds-caption text-fg-tertiary">{{
                    itemStatus(row.item) || 'Sans statut'
                  }}</span>
                </span>
                <span
                  v-if="columnIds.includes('dueAt')"
                  class="shrink-0 max-sm:order-2 max-sm:min-w-32 max-sm:flex-1 sm:w-32"
                >
                  <InlineDate
                    :model-value="itemDueAt(row.item)"
                    :label="`Échéance de ${itemTitle(row.item)}`"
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
                  <span class="sr-only">{{ field.name }} :</span>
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
                  :label="`Actions de ${itemTitle(row.item)}`"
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
              :aria-label="`Ajouter dans ${section.label || 'la liste'}`"
              @submit.prevent="submitAdd(section.key)"
            >
              <input
                v-model="draft"
                :aria-label="`Titre du nouvel élément dans ${section.label || 'la liste'}`"
                placeholder="Titre, puis Entrée"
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
              @click="openAdd(section.key)"
            >
              <Plus class="size-4" aria-hidden="true" />Ajouter<span class="sr-only">
                dans {{ section.label || 'la liste' }}</span
              >
            </button>
          </li>
        </ul>
      </Collapse>
    </section>
    <footer
      v-if="amountColumnIds?.length && totals"
      class="rounded-lg border border-line-subtle bg-subtle px-3 py-2"
      aria-label="Totaux financiers de la vue"
    >
      <p class="ds-body-sm-strong">Totaux de la vue</p>
      <div class="mt-1 flex flex-wrap gap-x-6 gap-y-1">
        <span v-for="column in amountColumnIds" :key="column" class="tabular-nums">
          {{ fieldLabel(fieldColumns.find((field) => `field:${field.id}` === column)!) }} :
          {{ euros(totals[column]?.sumCents ?? 0) }}
          <span class="text-fg-tertiary">
            (moy. {{ euros(totals[column]?.averageCents ?? 0) }})
          </span>
        </span>
      </div>
      <div
        v-for="[group, values] in Object.entries(groupTotals ?? {}).sort(([left], [right]) =>
          left.localeCompare(right, 'fr'),
        )"
        :key="group"
        class="mt-1 flex flex-wrap gap-x-6 gap-y-1 text-sm text-fg-secondary"
      >
        <span v-for="column in amountColumnIds" :key="column" class="tabular-nums">
          {{ group }} ·
          {{ fieldLabel(fieldColumns.find((field) => `field:${field.id}` === column)!) }}:
          {{ euros(values[column]?.sumCents ?? 0) }}
        </span>
      </div>
    </footer>
  </div>
</template>
