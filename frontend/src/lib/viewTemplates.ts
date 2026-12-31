import type { OrganizationField, SavedView } from '@/lib/api'
import { fieldColumn, fieldIdOf, isFieldColumn } from '@/lib/customFields'
import {
  filterExpressionFromState,
  filterLeaves,
  isFilterGroup,
  VIEW_KINDS,
  withFilterExpression,
  type FilterExpression,
  type ViewFilterNode,
  type ViewState,
} from '@/lib/listViews'
import { t } from '@/i18n'
import { compareText } from '@/i18n/format'

/** Location of a view template: outside any list. */
export const TEMPLATE_LOCATION = { level: 'template' as const }

export const isViewTemplate = (view: SavedView) => view.location?.level === 'template'

/** Active view templates, sorted by name. */
export const activeViewTemplates = (views: SavedView[]) =>
  views
    .filter((view) => isViewTemplate(view) && !view.archivedAt && view.configuration)
    .sort((a, b) => compareText(a.name, b.name))

export type TemplateTarget = {
  /** Fields of the list where the template was saved. */
  sourceFields: OrganizationField[]
  /** Fields and statuses of the list that receives the view. */
  targetFields: OrganizationField[]
  targetStatuses: string[]
}

export type AdaptedTemplate = {
  state: ViewState
  /** Settings of the template that have no equivalent in the target list. */
  dropped: string[]
}

const fieldKey = (field: OrganizationField) =>
  `${field.type}\u0000${field.name.trim().toLowerCase()}`

const STATUS_FIELD = 'status'

/**
 * Applies a template to another list: custom fields are matched by name and type (ids change from
 * one list to another), statuses by name; what has no equivalent is removed and reported.
 */
export function adaptTemplateState(state: ViewState, target: TemplateTarget): AdaptedTemplate {
  const byKey = new Map(
    target.targetFields.filter((f) => !f.archivedAt).map((f) => [fieldKey(f), f]),
  )
  const sourceById = new Map(target.sourceFields.map((field) => [field.id, field]))
  const targetIds = new Set(target.targetFields.filter((f) => !f.archivedAt).map((f) => f.id))
  const statuses = new Set(target.targetStatuses)
  const dropped = new Set<string>()

  const mapField = (field: string): string | undefined => {
    if (!isFieldColumn(field)) return field
    const id = fieldIdOf(field)
    if (targetIds.has(id)) return field
    const source = sourceById.get(id)
    const match = source && byKey.get(fieldKey(source))
    if (match) return fieldColumn(match.id)
    dropped.add(
      source
        ? t('view.template.droppedField', { name: source.name })
        : t('view.template.droppedDeleted'),
    )
    return undefined
  }
  const keepStatuses = (values: string[]) => {
    const kept = values.filter((value) => statuses.has(value))
    for (const value of values)
      if (!statuses.has(value)) dropped.add(t('view.template.droppedStatus', { name: value }))
    return kept
  }
  const mapNode = (node: ViewFilterNode): ViewFilterNode | undefined => {
    if (isFilterGroup(node)) {
      const children = node.children
        .map(mapNode)
        .filter((child): child is ViewFilterNode => !!child)
      return children.length ? { ...node, children } : undefined
    }
    const field = mapField(node.field)
    if (!field) return undefined
    if (field !== STATUS_FIELD || !node.values.length) return { ...node, field }
    const values = keepStatuses(node.values)
    return values.length ? { ...node, field, values } : undefined
  }

  const expression = filterExpressionFromState(state)
  const filters: FilterExpression = {
    ...expression,
    children: expression.children.map(mapNode).filter((child): child is ViewFilterNode => !!child),
  }
  const columns = state.columns.map(mapField).filter((field): field is string => !!field)
  const sorts = state.sorts.flatMap((sort) => {
    const field = mapField(sort.field)
    return field ? [{ ...sort, field }] : []
  })
  const groupBy = state.groupBy ? (mapField(state.groupBy) ?? '') : ''
  const adapted = withFilterExpression(
    {
      ...state,
      columns: columns.length ? columns : ['title'],
      sorts,
      groupBy,
      visibleStatuses: keepStatuses(state.visibleStatuses),
    },
    filters,
  )
  return { state: adapted, dropped: [...dropped] }
}

const listOf = (labels: string[]) => [...new Set(labels)].join(', ')

/**
 * What a template keeps from the view, in plain words, for the save dialog: type, filters, sorts,
 * columns, grouping and displayed statuses. `label` turns a column into its label.
 */
export function templateSummary(state: ViewState, label: (field: string) => string): string[] {
  const kind = VIEW_KINDS.find((entry) => entry.kind === state.kind)?.label ?? t('common.view')
  const filters = filterLeaves(filterExpressionFromState(state))
  const lines = [
    t('view.summary.kind', { kind }),
    filters.length
      ? t('view.summary.filters', {
          number: filters.length,
          fields: listOf(filters.map((filter) => label(filter.field))),
        })
      : t('view.summary.noFilter'),
    state.sorts.length
      ? t('view.summary.sort', {
          fields: listOf(
            state.sorts.map((sort) =>
              sort.direction === 'desc'
                ? t('view.summary.descending', { field: label(sort.field) })
                : t('view.summary.ascending', { field: label(sort.field) }),
            ),
          ),
        })
      : t('view.summary.noSort'),
    t('view.summary.columns', { columns: listOf(state.columns.map(label)) }),
  ]
  if (state.groupBy) lines.push(t('view.summary.group', { field: label(state.groupBy) }))
  if (state.visibleStatuses.length)
    lines.push(t('view.summary.statuses', { statuses: listOf(state.visibleStatuses) }))
  return lines
}
