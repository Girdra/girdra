import { json, query, request } from '@/lib/api/client'
import { activeWorkspaceId } from '@/lib/workspaceScope'
import type { Checklist } from '@/lib/api'
import type { RecurrenceFrequency } from '@/lib/api/recurrence'

/**
 * Field definition carried by a template: the real field is created in the list that installs it.
 */
export type ItemTemplateField = {
  name: string
  type: string
  order: number
  options: string[]
}
/** Versioned item template: values suggested on creation, which can always be changed before. */
export type ItemTemplate = {
  id: string
  workspaceId?: string
  name: string
  itemType: string
  description: string
  body: string
  defaultStatus: string
  fields: ItemTemplateField[]
  relations: Array<{ domain: string; id: string }>
  recurrenceFrequency?: RecurrenceFrequency | ''
  recurrenceInterval?: number
  /** Copied unchecked into the items created from the template. */
  checklists?: Checklist[]
  /** `personal` for a template written by the member. */
  provenance: string
  version: number
  archivedAt?: string | null
}
export type ItemTemplateInput = Partial<
  Pick<
    ItemTemplate,
    | 'description'
    | 'body'
    | 'defaultStatus'
    | 'fields'
    | 'relations'
    | 'recurrenceFrequency'
    | 'recurrenceInterval'
    | 'checklists'
  >
> &
  Pick<ItemTemplate, 'name' | 'itemType'>
export const listItemTemplates = (archived?: boolean, workspaceId = activeWorkspaceId.value) =>
  request<ItemTemplate[]>(`/v1/item-templates${query({ workspaceId, archived })}`)
export const createItemTemplate = (body: ItemTemplateInput) =>
  request<ItemTemplate>(
    '/v1/item-templates',
    json('POST', { ...body, workspaceId: activeWorkspaceId.value }),
  )
export const saveItemTemplate = (template: ItemTemplate, changes: Partial<ItemTemplateInput>) =>
  request<ItemTemplate>(
    `/v1/item-templates/${encodeURIComponent(template.id)}`,
    json('PUT', {
      workspaceId: template.workspaceId || activeWorkspaceId.value,
      name: template.name,
      itemType: template.itemType,
      description: template.description,
      body: template.body,
      defaultStatus: template.defaultStatus,
      fields: template.fields,
      relations: template.relations,
      ...changes,
      version: template.version,
    }),
  )
export const archiveItemTemplate = (template: ItemTemplate) =>
  request<ItemTemplate>(
    `/v1/item-templates/${encodeURIComponent(template.id)}/archive`,
    json('POST', { version: template.version }),
  )
export const restoreItemTemplate = (template: ItemTemplate) =>
  request<ItemTemplate>(
    `/v1/item-templates/${encodeURIComponent(template.id)}/restore`,
    json('POST', { version: template.version }),
  )
