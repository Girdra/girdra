<script setup lang="ts">
import { computed } from 'vue'
import {
  ArrowUpDown,
  Columns3,
  Ellipsis,
  Layers,
  ListFilter,
  Search,
  SlidersHorizontal,
  UserRoundCheck,
} from '@/components/icons'
import Popover from '@/components/ui/Popover.vue'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import type { AutosaveStatus } from '@/composables/useListViews'
import type { OrganizationField } from '@/lib/api'
import { fieldColumn } from '@/lib/customFields'
import {
  GROUP_LABELS,
  filterExpressionFromState,
  isAssignedToMe,
  isCompleteFilter,
  toggleAssignedToMe,
  viewControls,
  withFilterExpression,
  type FilterExpression,
  type ViewState,
} from '@/lib/listViews'
import ViewColumnsPanel from './ViewColumnsPanel.vue'
import ViewDisplayPanel from './ViewDisplayPanel.vue'
import ViewFilterPanel from './ViewFilterPanel.vue'
import ViewSaveControls from './ViewSaveControls.vue'
import ViewSortPanel from './ViewSortPanel.vue'
import { t } from '@/i18n'

/**
 * Control bar of a view: search, filters, grouping, multiple sort, columns, density and saving.
 * Below 768 px it scrolls and gathers columns and density in “More” instead of overflowing.
 */
const props = defineProps<{
  state: ViewState
  search: string
  statuses: string[]
  types: string[]
  /** Custom fields of the list, offered as columns, sorts and filters. */
  fields?: OrganizationField[]
  dirty: boolean
  canSave: boolean
  /**
   * Member who is not an administrator: filters and sorts for themselves, without saving the view.
   */
  readonly?: boolean
  isProtected: boolean
  autosave: boolean
  autosaveStatus?: AutosaveStatus
  busy?: boolean
  /** Statuses of the list in workflow order: columns offered by the Board. */
  listStatuses?: string[]
}>()
const emit = defineEmits<{
  'update:state': [state: ViewState]
  'update:search': [value: string]
  save: []
  'save-as-new': []
  revert: []
  'add-field': []
  autosave: [enabled: boolean]
}>()

const patch = (changes: Partial<ViewState>) => emit('update:state', { ...props.state, ...changes })
const updateFilterExpression = (expression: FilterExpression) =>
  emit('update:state', withFilterExpression(props.state, expression))
const assignedToMe = computed(() => isAssignedToMe(props.state))
const toggleMine = () => emit('update:state', toggleAssignedToMe(props.state))
const customFields = computed(() => props.fields ?? [])
const groupOptions = computed(() => [
  ...Object.entries(GROUP_LABELS),
  ...customFields.value
    .filter((field) => field.type === 'tags' || field.provenance === 'standard:priority')
    .map((field) => [fieldColumn(field.id), field.name] as [string, string]),
])
const groupLabel = computed(
  () =>
    GROUP_LABELS[props.state.groupBy] ??
    customFields.value.find((field) => fieldColumn(field.id) === props.state.groupBy)?.name ??
    GROUP_LABELS['']!,
)
const activeFilters = computed(() => props.state.filters.filter(isCompleteFilter).length)
const columnCount = computed(() => props.state.columns.length)
/** Only the settings that have an effect in this type of view are offered. */
const controls = computed(() => viewControls(props.state.kind))
const badge = 'ds-caption rounded-full bg-brand px-1.5 text-fg-on-brand tabular-nums'
/** Toolbar buttons: without a border. */
const ghost = 'h-7 border-transparent bg-transparent px-2 text-fg-secondary hover:text-foreground'
</script>

<template>
  <div class="@container space-y-2 py-1.5">
    <div class="flex flex-wrap items-center gap-1" role="toolbar" :aria-label="t('viewBar.label')">
      <Popover
        v-if="controls.group"
        :label="t('viewBar.group')"
        :trigger-label="state.groupBy ? t('viewBar.groupValue', { name: groupLabel }) : undefined"
        trigger-class="h-6 rounded-full border-transparent bg-tag-brand px-2.5 text-tag-brand-fg hover:bg-tag-brand max-sm:size-11 max-sm:justify-center max-sm:gap-0.5 max-sm:px-0"
      >
        <template #trigger>
          <Layers class="size-3.5" aria-hidden="true" /><span
            class="max-sm:sr-only @max-3xl:sr-only"
            >{{
              state.groupBy ? t('viewBar.groupValue', { name: groupLabel }) : t('viewBar.group')
            }}</span
          >
        </template>
        <p id="group-by-label" class="ds-caption mb-1 font-medium text-fg-secondary">
          {{ t('viewBar.groupBy') }}
        </p>
        <RadioGroup
          class="gap-0.5"
          aria-labelledby="group-by-label"
          :model-value="state.groupBy || 'none'"
          @update:model-value="patch({ groupBy: $event === 'none' ? '' : String($event) })"
        >
          <label
            v-for="[value, label] in groupOptions"
            :key="value"
            class="flex min-h-8 cursor-pointer items-center gap-2"
          >
            <RadioGroupItem :value="value || 'none'" />
            <span class="min-w-0 truncate" :title="label">{{ label }}</span>
          </label>
        </RadioGroup>
      </Popover>
      <slot name="leading" />
      <div class="hidden flex-1 sm:block" />
      <label class="relative min-w-28 flex-1 basis-28 md:max-w-48">
        <span class="sr-only">{{ t('viewBar.search') }}</span>
        <Search
          class="pointer-events-none absolute top-[0.9rem] left-2 size-3.5 text-ic-secondary md:top-1.5 md:left-2.5"
          aria-hidden="true"
        />
        <input
          :value="search"
          type="search"
          :placeholder="t('common.searchAction')"
          class="ds-body-sm h-11 w-full rounded-md border border-transparent bg-transparent pr-1 pl-7 hover:bg-hover focus:border-line-input focus:bg-surface focus-visible:shadow-focus md:pr-2 md:pl-8 focus-visible:outline-none md:h-7"
          @input="emit('update:search', ($event.target as HTMLInputElement).value)"
        />
      </label>

      <button
        type="button"
        :aria-pressed="assignedToMe"
        :class="[
          'ds-body-sm inline-flex shrink-0 items-center gap-1.5 rounded-lg border font-medium focus-visible:shadow-focus focus-visible:outline-none max-sm:size-11 max-sm:justify-center max-sm:gap-0.5 max-sm:px-0',
          ghost,
          assignedToMe && 'bg-selected text-fg-brand',
        ]"
        @click="toggleMine"
      >
        <UserRoundCheck class="size-3.5" aria-hidden="true" /><span
          class="max-sm:sr-only @max-3xl:sr-only"
          >{{ t('viewBar.assignedToMe') }}</span
        >
      </button>

      <Popover
        :label="t('viewBar.filter')"
        :trigger-label="
          activeFilters ? t('viewBar.filterCount', { number: activeFilters }) : undefined
        "
        panel-class="w-[min(26rem,calc(100vw-1rem))]"
        :trigger-class="`${ghost} max-sm:size-11 max-sm:justify-center max-sm:gap-0.5 max-sm:px-0`"
      >
        <template #trigger>
          <ListFilter class="size-3.5" aria-hidden="true" /><span
            class="max-sm:sr-only @max-3xl:sr-only"
            >{{ t('viewBar.filter') }}</span
          ><span v-if="activeFilters" :class="badge">{{ ` ${activeFilters}` }}</span>
        </template>
        <ViewFilterPanel
          :expression="filterExpressionFromState(state)"
          :statuses="statuses"
          :types="types"
          :fields="customFields"
          @update:expression="updateFilterExpression"
        />
      </Popover>

      <Popover
        :label="t('viewBar.sort')"
        :trigger-label="
          state.sorts.length ? t('viewBar.sortCount', { number: state.sorts.length }) : undefined
        "
        panel-class="w-[min(28rem,calc(100vw-1rem))]"
        :trigger-class="`${ghost} max-sm:size-11 max-sm:justify-center max-sm:gap-0.5 max-sm:px-0`"
      >
        <template #trigger>
          <ArrowUpDown class="size-3.5" aria-hidden="true" /><span
            class="max-sm:sr-only @max-3xl:sr-only"
            >{{ t('viewBar.sort') }}</span
          ><span v-if="state.sorts.length" :class="badge">{{ ` ${state.sorts.length}` }}</span>
        </template>
        <ViewSortPanel
          :sorts="state.sorts"
          :fields="customFields"
          @update:sorts="patch({ sorts: $event })"
        />
      </Popover>

      <Popover
        :label="t('viewBar.columns')"
        :trigger-label="t('viewBar.columnCount', { number: columnCount })"
        :trigger-class="`${ghost} hidden md:inline-flex`"
      >
        <template #trigger>
          <Columns3 class="size-3.5" aria-hidden="true" /><span class="@max-3xl:sr-only">{{
            t('viewBar.columns')
          }}</span
          ><span class="text-fg-secondary">{{ ` ${columnCount}` }}</span>
        </template>
        <ViewColumnsPanel
          :columns="state.columns"
          :fields="customFields"
          @update:columns="patch({ columns: $event })"
          @add-field="emit('add-field')"
        />
      </Popover>

      <Popover :label="t('viewBar.customize')" :trigger-class="`${ghost} hidden md:inline-flex`">
        <template #trigger>
          <SlidersHorizontal class="size-3.5" aria-hidden="true" /><span class="@max-3xl:sr-only">{{
            t('viewBar.customize')
          }}</span>
        </template>
        <ViewDisplayPanel
          name="display"
          :kind="state.kind"
          :density="state.density"
          :children="state.children"
          :hide-closed="state.hideClosed"
          :statuses="listStatuses"
          :visible-statuses="state.visibleStatuses"
          :show-empty-columns="state.showEmptyColumns"
          @update:density="patch({ density: $event })"
          @update:children="patch({ children: $event })"
          @update:hide-closed="patch({ hideClosed: $event })"
          @update:visible-statuses="patch({ visibleStatuses: $event })"
          @update:show-empty-columns="patch({ showEmptyColumns: $event })"
        />
      </Popover>

      <Popover
        :label="t('viewBar.more')"
        panel-class="w-[min(20rem,calc(100vw-1rem))]"
        :trigger-class="`${ghost} md:hidden max-sm:size-11 max-sm:justify-center max-sm:gap-0.5 max-sm:px-0`"
      >
        <template #trigger
          ><Ellipsis class="size-3.5" aria-hidden="true" /><span
            class="max-sm:sr-only @max-3xl:sr-only"
            >{{ t('viewBar.more') }}</span
          ></template
        >
        <div class="grid gap-4">
          <ViewColumnsPanel
            :columns="state.columns"
            :fields="customFields"
            @update:columns="patch({ columns: $event })"
            @add-field="emit('add-field')"
          />
          <ViewDisplayPanel
            name="more"
            :kind="state.kind"
            :density="state.density"
            :children="state.children"
            :hide-closed="state.hideClosed"
            :statuses="listStatuses"
            :visible-statuses="state.visibleStatuses"
            :show-empty-columns="state.showEmptyColumns"
            @update:density="patch({ density: $event })"
            @update:children="patch({ children: $event })"
            @update:hide-closed="patch({ hideClosed: $event })"
            @update:visible-statuses="patch({ visibleStatuses: $event })"
            @update:show-empty-columns="patch({ showEmptyColumns: $event })"
          />
        </div>
      </Popover>

      <ViewSaveControls
        v-if="!readonly"
        class="shrink-0"
        :dirty="dirty"
        :can-save="canSave"
        :is-protected="isProtected"
        :autosave="autosave"
        :autosave-status="autosaveStatus"
        :busy="busy"
        @save="emit('save')"
        @save-as-new="emit('save-as-new')"
        @revert="emit('revert')"
        @autosave="emit('autosave', $event)"
      />
    </div>
  </div>
</template>
