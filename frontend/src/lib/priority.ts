import type { OrganizationField } from '@/lib/api'

/** Levels of the standard priority, from the most to the least urgent. */
export const PRIORITY_LEVELS = ['urgent', 'high', 'normal', 'low'] as const
export type PriorityLevel = (typeof PRIORITY_LEVELS)[number]

/** Provenance of the standard priority field of every list. */
export const PRIORITY_PROVENANCE = 'standard:priority'

/**
 * Level of a priority: its rank among the options of the list, which go from the most to the least
 * urgent. The label is only displayed. An option the list no longer offers has no level.
 */
export const priorityLevel = (
  options: readonly string[] | undefined,
  option: string,
): PriorityLevel | undefined => PRIORITY_LEVELS[options?.indexOf(option) ?? -1]

/** The standard priority field of a list. A field that only shares its name is an ordinary field. */
export const priorityField = (
  fields: readonly OrganizationField[],
): OrganizationField | undefined =>
  fields.find((field) => field.provenance === PRIORITY_PROVENANCE && !field.archivedAt)
