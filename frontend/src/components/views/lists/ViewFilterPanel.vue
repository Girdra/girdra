<script setup lang="ts">
import { useHouseholdMembers } from '@/composables/useHouseholdMembers'
import { useTaskTypes } from '@/composables/useTaskTypes'
import { ASSIGNEE_ME, assignableMembers, assigneeLabel } from '@/lib/assignees'
import { Plus, Trash2 } from '@/components/icons'
import SelectField from '@/components/ds/SelectField.vue'
import Button from '@/components/ui/Button.vue'
import Input from '@/components/ui/Input.vue'
import DateField from '@/components/views/lists/DateField.vue'
import { Checkbox } from '@/components/ui/checkbox'
import type { OrganizationField } from '@/lib/api'
import { fieldColumn, fieldIdOf, isFieldColumn } from '@/lib/customFields'
import {
  FILTER_FIELDS,
  MAX_FILTERS,
  MAX_FILTER_EXPRESSION_NODES,
  MAX_FILTER_GROUP_DEPTH,
  filterOperatorsFor,
  isCompleteFilter,
  isFilterGroup,
  withOperator,
  type FilterExpression,
  type FilterLogic,
  type ViewFilter,
  type ViewFilterNode,
} from '@/lib/listViews'
import { t } from '@/i18n'

defineOptions({ name: 'ViewFilterPanel' })

const props = withDefaults(
  defineProps<{
    expression: FilterExpression
    statuses: string[]
    types: string[]
    fields: OrganizationField[]
    level?: number
    startFilterIndex?: number
    root?: boolean
    totalFilterCount?: number
    totalNodeCount?: number
  }>(),
  { level: 0, startFilterIndex: 0, root: true },
)
const emit = defineEmits<{
  'update:expression': [expression: FilterExpression]
  'remove-group': []
}>()

const logicOptions = [
  { value: 'and', label: t('viewFilter.all') },
  { value: 'or', label: t('viewFilter.any') },
]
const fieldOptions = () => [
  ...FILTER_FIELDS.map((entry) => ({ value: entry.field, label: entry.label })),
  ...props.fields.map((field) => ({ value: fieldColumn(field.id), label: field.name })),
]
const customOf = (filter: ViewFilter) =>
  isFieldColumn(filter.field)
    ? props.fields.find((field) => field.id === fieldIdOf(filter.field))
    : undefined
const operatorOptions = (filter: ViewFilter) =>
  filterOperatorsFor(filter.field, customOf(filter)).map((entry) => ({
    value: entry.operator,
    label: entry.label,
  }))
const yesNo = [
  { value: 'true', label: t('common.yes') },
  { value: 'false', label: t('common.no') },
]
const countLeaves = (node: ViewFilterNode): number =>
  isFilterGroup(node) ? node.children.reduce((sum, child) => sum + countLeaves(child), 0) : 1
const countNodes = (node: ViewFilterNode): number =>
  isFilterGroup(node) ? 1 + node.children.reduce((sum, child) => sum + countNodes(child), 0) : 1
const hasCompleteFilter = (node: ViewFilterNode): boolean =>
  isFilterGroup(node) ? node.children.some(hasCompleteFilter) : isCompleteFilter(node)
const completeChildCount = () => props.expression.children.filter(hasCompleteFilter).length
const globalFilterCount = () => props.totalFilterCount ?? countLeaves(props.expression)
const globalNodeCount = () => props.totalNodeCount ?? countNodes(props.expression)
const canAddFilter = () =>
  globalFilterCount() < MAX_FILTERS && globalNodeCount() < MAX_FILTER_EXPRESSION_NODES
const canAddGroup = () =>
  props.level < MAX_FILTER_GROUP_DEPTH && globalNodeCount() < MAX_FILTER_EXPRESSION_NODES
const filterIndexAt = (index: number) =>
  props.startFilterIndex +
  props.expression.children.slice(0, index).reduce((sum, node) => sum + countLeaves(node), 0)
const patch = (children: ViewFilterNode[]) =>
  emit('update:expression', { ...props.expression, children })

function updateFilter(index: number, change: Partial<ViewFilter>) {
  const node = props.expression.children[index]
  if (!node || isFilterGroup(node)) return
  patch(
    props.expression.children.map((child, position) =>
      position === index ? { ...node, ...change } : child,
    ),
  )
}
function changeField(index: number, field: string) {
  const node = props.expression.children[index]
  if (!node || isFilterGroup(node) || node.field === field) return
  const custom = isFieldColumn(field)
    ? props.fields.find((entry) => entry.id === fieldIdOf(field))
    : undefined
  updateFilter(index, {
    field,
    operator: filterOperatorsFor(field, custom)[0]!.operator,
    values: [],
  })
}
function changeOperator(index: number, operator: string) {
  const node = props.expression.children[index]
  if (!node || isFilterGroup(node) || node.operator === operator) return
  updateFilter(index, { ...withOperator(node, operator) })
}
function addFilter() {
  if (!canAddFilter()) return
  patch([
    ...props.expression.children,
    { kind: 'filter', field: 'title', operator: 'contains', values: [''] },
  ])
}
function addGroup() {
  if (!canAddGroup()) return
  patch([...props.expression.children, { kind: 'group', logic: 'and', children: [] }])
}
function removeChild(index: number) {
  patch(props.expression.children.filter((_, position) => position !== index))
}
function toggleValue(index: number, value: string) {
  const node = props.expression.children[index]
  if (!node || isFilterGroup(node)) return
  updateFilter(index, {
    values: node.values.includes(value)
      ? node.values.filter((entry) => entry !== value)
      : [...node.values, value],
  })
}
const needsNoValue = (filter: ViewFilter) => ['empty', 'not-empty'].includes(filter.operator)
const { labelOf } = useTaskTypes()
const household = useHouseholdMembers()
if (props.root) void household.load()
const choices = (filter: ViewFilter) => {
  if (filter.field === 'status') return props.statuses
  if (filter.field === 'type') return props.types
  if (filter.field === 'assignees')
    return [ASSIGNEE_ME, ...assignableMembers(household.members.value).map((member) => member.id)]
  return customOf(filter)?.options ?? []
}
const choiceLabel = (filter: ViewFilter, value: string) =>
  filter.field === 'assignees'
    ? assigneeLabel(value, household.members.value)
    : filter.field === 'type'
      ? labelOf(value)
      : value
const isChoice = (filter: ViewFilter) =>
  filter.field === 'status' ||
  filter.field === 'type' ||
  filter.field === 'assignees' ||
  ['select', 'multi-select', 'tags', 'relation'].includes(customOf(filter)?.type ?? '')
const isYesNo = (filter: ViewFilter) =>
  filter.field === 'hasParent' ||
  filter.field === 'isParent' ||
  customOf(filter)?.type === 'checkbox'
const isText = (filter: ViewFilter) =>
  filter.field === 'title' ||
  filter.field === 'portalVotes' ||
  (filter.field === 'completedAt' &&
    ['older-than-days', 'newer-than-days'].includes(filter.operator)) ||
  ['parentId', 'parentType', 'depth', 'descendants'].includes(filter.field) ||
  (isFieldColumn(filter.field) && customOf(filter)?.type !== 'date')
const isNumber = (filter: ViewFilter) =>
  filter.field === 'depth' ||
  filter.field === 'portalVotes' ||
  (filter.field === 'completedAt' &&
    ['older-than-days', 'newer-than-days'].includes(filter.operator)) ||
  ['number', 'amount'].includes(customOf(filter)?.type ?? '')
const placeholder = (filter: ViewFilter) =>
  filter.field === 'depth'
    ? t('viewFilter.depth')
    : filter.field === 'title' || filter.operator === 'contains'
      ? t('viewFilter.textPlaceholder')
      : t('viewFilter.value')
</script>

<template>
  <section
    class="space-y-3 rounded-lg border border-line-subtle p-2"
    :class="root ? '' : 'border-l-2 border-l-brand bg-subtle'"
    role="group"
    :aria-label="root ? t('viewFilter.title') : t('viewFilter.groupLevel', { level })"
  >
    <div class="flex items-center gap-2">
      <SelectField
        v-if="completeChildCount() > 1"
        class="h-8 flex-1"
        :aria-label="root ? t('viewFilter.combine') : t('viewFilter.combineGroup', { level })"
        :model-value="expression.logic"
        :options="logicOptions"
        @update:model-value="
          emit('update:expression', { ...expression, logic: $event as FilterLogic })
        "
      />
      <span v-else class="ds-caption flex-1 text-fg-secondary">
        {{ expression.logic === 'and' ? t('viewFilter.all') : t('viewFilter.anyShort') }}
      </span>
      <Button
        v-if="!root"
        variant="ghost"
        size="icon"
        class="size-8 shrink-0"
        :aria-label="t('viewFilter.deleteGroup')"
        @click="emit('remove-group')"
      >
        <Trash2 class="size-4" aria-hidden="true" />
      </Button>
    </div>

    <p v-if="!expression.children.length" class="ds-caption text-fg-secondary">
      {{ t('viewFilter.emptyGroup') }}
    </p>

    <template v-for="(node, index) in expression.children" :key="index">
      <ViewFilterPanel
        v-if="isFilterGroup(node)"
        :expression="node"
        :statuses="statuses"
        :types="types"
        :fields="fields"
        :level="level + 1"
        :start-filter-index="filterIndexAt(index)"
        :total-filter-count="globalFilterCount()"
        :total-node-count="globalNodeCount()"
        :root="false"
        @update:expression="
          patch(expression.children.map((child, position) => (position === index ? $event : child)))
        "
        @remove-group="removeChild(index)"
      />
      <div
        v-else
        class="space-y-2 rounded-lg border border-line-subtle p-2"
        role="group"
        :aria-label="t('viewFilter.filter', { number: filterIndexAt(index) + 1 })"
      >
        <div class="flex gap-2">
          <SelectField
            class="h-8 max-w-40 md:h-8"
            :aria-label="t('viewFilter.fieldOf', { number: filterIndexAt(index) + 1 })"
            :model-value="node.field"
            :options="fieldOptions()"
            @update:model-value="changeField(index, $event)"
          />
          <SelectField
            class="h-8 flex-1 md:h-8"
            :aria-label="t('viewFilter.operatorOf', { number: filterIndexAt(index) + 1 })"
            :model-value="node.operator"
            :options="operatorOptions(node)"
            @update:model-value="changeOperator(index, $event)"
          />
          <Button
            variant="ghost"
            size="icon"
            class="size-8 shrink-0"
            :aria-label="t('viewFilter.delete', { number: filterIndexAt(index) + 1 })"
            @click="removeChild(index)"
          >
            <Trash2 class="size-4" aria-hidden="true" />
          </Button>
        </div>

        <template v-if="!needsNoValue(node)">
          <div
            v-if="isChoice(node)"
            class="flex flex-wrap gap-x-4 gap-y-1"
            role="group"
            :aria-label="t('viewFilter.valuesOf', { number: filterIndexAt(index) + 1 })"
          >
            <label
              v-for="value in choices(node)"
              :key="value"
              class="flex min-h-8 min-w-0 cursor-pointer items-center gap-1.5"
            >
              <Checkbox
                :model-value="node.values.includes(value)"
                @update:model-value="toggleValue(index, value)"
              />
              <span class="max-w-40 truncate" :title="choiceLabel(node, value)">{{
                choiceLabel(node, value)
              }}</span>
            </label>
            <span v-if="!choices(node).length" class="text-fg-secondary">{{
              t('viewFilter.noValues')
            }}</span>
          </div>
          <SelectField
            v-else-if="isYesNo(node)"
            class="h-8 md:h-8"
            :model-value="node.values[0] ?? ''"
            :options="yesNo"
            :placeholder="t('field.choosePlaceholder')"
            :aria-label="t('viewFilter.valueOf', { number: filterIndexAt(index) + 1 })"
            @update:model-value="updateFilter(index, { values: [$event] })"
          />
          <Input
            v-else-if="isText(node)"
            :model-value="node.values[0] ?? ''"
            :aria-label="t('viewFilter.valueOf', { number: filterIndexAt(index) + 1 })"
            :placeholder="placeholder(node)"
            :type="isNumber(node) ? 'number' : 'text'"
            :min="
              node.field === 'depth' ||
              node.field === 'portalVotes' ||
              (node.field === 'completedAt' &&
                ['older-than-days', 'newer-than-days'].includes(node.operator))
                ? '0'
                : undefined
            "
            :max="
              node.field === 'completedAt' &&
              ['older-than-days', 'newer-than-days'].includes(node.operator)
                ? '36500'
                : undefined
            "
            :step="
              node.field === 'completedAt' &&
              ['older-than-days', 'newer-than-days'].includes(node.operator)
                ? '1'
                : undefined
            "
            class="h-8"
            @update:model-value="updateFilter(index, { values: [$event] })"
          />
          <DateField
            v-else
            :model-value="node.values[0] ?? ''"
            :label="t('viewFilter.dateOf', { number: filterIndexAt(index) + 1 })"
            class="h-8"
            @change="updateFilter(index, { values: [$event] })"
          />
        </template>
      </div>
    </template>

    <div class="flex flex-wrap justify-between gap-2">
      <Button variant="outline" size="sm" :disabled="!canAddFilter()" @click="addFilter">
        <Plus class="size-3.5" aria-hidden="true" />
        {{ root ? t('viewFilter.add') : t('viewFilter.addCondition') }}
      </Button>
      <Button variant="outline" size="sm" :disabled="!canAddGroup()" @click="addGroup">
        <Plus class="size-3.5" aria-hidden="true" />{{ t('viewFilter.addGroup') }}
      </Button>
      <Button
        v-if="root && expression.children.length"
        variant="ghost"
        size="sm"
        @click="emit('update:expression', { kind: 'group', logic: 'and', children: [] })"
      >
        {{ t('viewFilter.clearAll') }}
      </Button>
    </div>
    <p v-if="!root" class="ds-caption text-fg-secondary">
      {{ t('viewFilter.nestedHint') }}
    </p>
  </section>
</template>
