import type {
  ItemTemplate,
  ItemTemplateInput,
  OrganizationField,
  OrganizationItem,
} from '@/lib/api'
import { fold } from '@/lib/search'
import { copyChecklists } from '@/lib/checklists'
import { t } from '@/i18n'
import { compareText } from '@/i18n/format'

/** Template written by the member (the server does not know any other origin yet). */
export const isPersonalTemplate = (template: ItemTemplate) =>
  !template.provenance || template.provenance === 'personal'

export const provenanceLabel = (template: ItemTemplate) =>
  isPersonalTemplate(template)
    ? t('itemTemplate.origin.personal')
    : t('itemTemplate.origin.builtin')

/**
 * Template made from an item: type, description, status and definitions of the fields it fills in.
 * The values of the fields are not copied, only their definition.
 */
export function templateFromItem(
  item: OrganizationItem,
  fields: OrganizationField[],
): ItemTemplateInput {
  const used = fields.filter((field) => !field.archivedAt && item.fields?.[field.id])
  return {
    name: item.title.trim() || t('newItem.template'),
    itemType: item.type || 'task',
    description: item.description,
    defaultStatus: item.status,
    fields: used.map((field, index) => ({
      name: field.name,
      type: field.type,
      order: field.order ?? index,
      options: field.options ?? [],
    })),
    ...(item.checklists?.length ? { checklists: copyChecklists(item.checklists) } : {}),
  }
}

/** Copy of a template: same content, separate name, version 1 and personal origin. */
export function duplicateOf(template: ItemTemplate): ItemTemplateInput {
  return {
    name: t('itemActions.copyName', { title: template.name }),
    itemType: template.itemType,
    description: template.description,
    body: template.body,
    defaultStatus: template.defaultStatus,
    fields: template.fields,
    relations: template.relations,
    ...(template.checklists?.length ? { checklists: copyChecklists(template.checklists) } : {}),
  }
}

export type TemplatePreview = {
  type: string
  description: string
  /**
   * Status that will be applied, or `undefined` when the list does not know that of the template.
   */
  status?: string
  statusIgnored?: string
  fields: Array<{ name: string; present: boolean }>
}

/**
 * What creating an item from `template` in a list will give: the status of the template is only
 * applied if the list knows it, and each field tells whether it already exists in the list.
 */
export function previewTemplate(
  template: ItemTemplate,
  statuses: string[],
  listFields: OrganizationField[],
): TemplatePreview {
  const status = template.defaultStatus
  const known = statuses.find((entry) => fold(entry) === fold(status))
  const names = new Set(listFields.filter((field) => !field.archivedAt).map((f) => fold(f.name)))
  return {
    type: template.itemType,
    description: template.description,
    ...(known ? { status: known } : status ? { statusIgnored: status } : {}),
    fields: [...template.fields]
      .sort((a, b) => a.order - b.order)
      .map((field) => ({ name: field.name, present: names.has(fold(field.name)) })),
  }
}

/** Templates that can be used for a creation: active, in alphabetical order. */
export const usableTemplates = (templates: ItemTemplate[]) =>
  templates.filter((template) => !template.archivedAt).sort((a, b) => compareText(a.name, b.name))
