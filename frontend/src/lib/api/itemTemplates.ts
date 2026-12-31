import { json, query, request } from '@/lib/api/client'
import { activeWorkspaceId } from '@/lib/workspaceScope'
import type { Checklist } from '@/lib/api'
import type { RecurrenceFrequency } from '@/lib/api/recurrence'

/** Définition de champ portée par un modèle : le champ réel est créé dans la liste qui l'installe. */
export type ItemTemplateField = {
  name: string
  type: string
  order: number
  options: string[]
}
/** Modèle d'item versionné : valeurs proposées à la création, toujours modifiables avant. */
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
  /** Copiées décochées dans les items créés depuis le modèle. */
  checklists?: Checklist[]
  /** `personal` pour un modèle écrit par l'utilisateur. */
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
