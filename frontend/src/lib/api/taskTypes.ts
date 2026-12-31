import { json, query, request } from '@/lib/api/client'
import { activeWorkspaceId } from '@/lib/workspaceScope'

/** Configurable item type: an item refers to it by its `name`. */
export type TaskType = {
  id: string
  workspaceId?: string
  name: string
  singularName: string
  pluralName: string
  icon: string
  color: string
  description: string
  order: number
  /** Statuses suggested by default for new items of this type (the first one counts). */
  statuses: string[]
  /** Names of the list fields associated with the type. */
  fields: string[]
  defaultForLists: boolean
  active: boolean
  version: number
  archivedAt?: string | null
}
export type TaskTypeInput = Partial<
  Pick<
    TaskType,
    | 'singularName'
    | 'pluralName'
    | 'icon'
    | 'color'
    | 'description'
    | 'order'
    | 'statuses'
    | 'fields'
    | 'defaultForLists'
    | 'active'
  >
> &
  Pick<TaskType, 'name'>
export const listTaskTypes = (archived?: boolean) =>
  request<TaskType[]>(`/v1/task-types${query({ workspaceId: activeWorkspaceId.value, archived })}`)
export const createTaskType = (body: TaskTypeInput) =>
  request<TaskType>(
    '/v1/task-types',
    json('POST', { active: true, ...body, workspaceId: activeWorkspaceId.value }),
  )
export const saveTaskType = (type: TaskType, changes: Partial<TaskTypeInput>) =>
  request<TaskType>(
    `/v1/task-types/${encodeURIComponent(type.id)}`,
    json('PUT', {
      workspaceId: type.workspaceId || activeWorkspaceId.value,
      name: type.name,
      singularName: type.singularName,
      pluralName: type.pluralName,
      icon: type.icon,
      color: type.color,
      description: type.description,
      order: type.order,
      statuses: type.statuses,
      fields: type.fields,
      defaultForLists: type.defaultForLists,
      active: type.active,
      ...changes,
      version: type.version,
    }),
  )
export const archiveTaskType = (type: TaskType) =>
  request<TaskType>(
    `/v1/task-types/${encodeURIComponent(type.id)}/archive`,
    json('POST', { version: type.version }),
  )
export const retireTaskType = (type: TaskType, targetTypeId: string) =>
  request<TaskType>(
    `/v1/task-types/${encodeURIComponent(type.id)}/replace-and-archive`,
    json('POST', { version: type.version, targetTypeId }),
  )
export const replaceBaseTaskType = (target: TaskType) =>
  request<TaskType>(
    '/v1/task-types/base-task/replace',
    json('POST', {
      workspaceId: target.workspaceId || activeWorkspaceId.value,
      targetTypeId: target.id,
      version: target.version,
    }),
  )
export const restoreTaskType = (type: TaskType) =>
  request<TaskType>(
    `/v1/task-types/${encodeURIComponent(type.id)}/restore`,
    json('POST', { version: type.version }),
  )
