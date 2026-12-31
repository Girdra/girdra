import type {
  ItemTemplate,
  ItemTemplateInput,
  OrganizationField,
  OrganizationItem,
} from '@/lib/api'
import { fold } from '@/lib/search'
import { copyChecklists } from '@/lib/checklists'

/** Modèle écrit par l'utilisateur (le serveur ne connaît pas encore d'autre origine). */
export const isPersonalTemplate = (template: ItemTemplate) =>
  !template.provenance || template.provenance === 'personal'

export const provenanceLabel = (template: ItemTemplate) =>
  isPersonalTemplate(template) ? 'Personnel' : 'Fourni'

/**
 * Modèle tiré d'un item : type, description, statut et définitions des champs qu'il renseigne.
 * Les valeurs des champs ne sont pas copiées, seulement leur définition.
 */
export function templateFromItem(
  item: OrganizationItem,
  fields: OrganizationField[],
): ItemTemplateInput {
  const used = fields.filter((field) => !field.archivedAt && item.fields?.[field.id])
  return {
    name: item.title.trim() || 'Modèle',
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

/** Copie d'un modèle : même contenu, nom distinct, version 1 et provenance personnelle. */
export function duplicateOf(template: ItemTemplate): ItemTemplateInput {
  return {
    name: `${template.name} (copie)`,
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
  /** Statut qui sera appliqué, ou `undefined` quand la liste ne connaît pas celui du modèle. */
  status?: string
  statusIgnored?: string
  fields: Array<{ name: string; present: boolean }>
}

/**
 * Ce que donnera la création d'un item depuis `template` dans une liste : le statut du modèle
 * n'est appliqué que si la liste le connaît, et chaque champ dit s'il existe déjà dans la liste.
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

/** Modèles utilisables à la création : actifs, par ordre alphabétique. */
export const usableTemplates = (templates: ItemTemplate[]) =>
  templates
    .filter((template) => !template.archivedAt)
    .sort((a, b) => a.name.localeCompare(b.name, 'fr'))
