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

/** Emplacement d'un modèle de vue : hors de toute liste. */
export const TEMPLATE_LOCATION = { level: 'template' as const }

export const isViewTemplate = (view: SavedView) => view.location?.level === 'template'

/** Modèles de vue actifs, triés par nom. */
export const activeViewTemplates = (views: SavedView[]) =>
  views
    .filter((view) => isViewTemplate(view) && !view.archivedAt && view.configuration)
    .sort((a, b) => a.name.localeCompare(b.name, 'fr'))

export type TemplateTarget = {
  /** Champs de la liste où le modèle a été enregistré. */
  sourceFields: OrganizationField[]
  /** Champs et statuts de la liste qui reçoit la vue. */
  targetFields: OrganizationField[]
  targetStatuses: string[]
}

export type AdaptedTemplate = {
  state: ViewState
  /** Réglages du modèle qui n'ont pas d'équivalent dans la liste cible. */
  dropped: string[]
}

const fieldKey = (field: OrganizationField) =>
  `${field.type}\u0000${field.name.trim().toLocaleLowerCase('fr')}`

const STATUS_FIELD = 'status'

/**
 * Applique un modèle à une autre liste : les champs personnalisés sont retrouvés par nom et type
 * (les identifiants changent d'une liste à l'autre), les statuts par nom ; ce qui n'a pas
 * d'équivalent est retiré et signalé.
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
    dropped.add(source ? `champ « ${source.name} »` : 'un champ supprimé')
    return undefined
  }
  const keepStatuses = (values: string[]) => {
    const kept = values.filter((value) => statuses.has(value))
    for (const value of values) if (!statuses.has(value)) dropped.add(`statut « ${value} »`)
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
 * Ce qu'un modèle garde de la vue, en clair, pour la fenêtre d'enregistrement : type, filtres,
 * tri, colonnes, regroupement et statuts affichés. `label` traduit une colonne en libellé.
 */
export function templateSummary(state: ViewState, label: (field: string) => string): string[] {
  const kind = VIEW_KINDS.find((entry) => entry.kind === state.kind)?.label ?? 'Vue'
  const filters = filterLeaves(filterExpressionFromState(state))
  const lines = [
    `Type de vue : ${kind}`,
    filters.length
      ? `Filtres (${filters.length}) : ${listOf(filters.map((filter) => label(filter.field)))}`
      : 'Aucun filtre',
    state.sorts.length
      ? `Tri : ${listOf(
          state.sorts.map(
            (sort) =>
              `${label(sort.field)} ${sort.direction === 'desc' ? 'décroissant' : 'croissant'}`,
          ),
        )}`
      : 'Aucun tri',
    `Colonnes : ${listOf(state.columns.map(label))}`,
  ]
  if (state.groupBy) lines.push(`Regroupement : ${label(state.groupBy)}`)
  if (state.visibleStatuses.length)
    lines.push(`Statuts affichés : ${listOf(state.visibleStatuses)}`)
  return lines
}
