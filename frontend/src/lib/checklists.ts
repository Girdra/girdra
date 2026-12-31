import type { Checklist, ChecklistProgress, OrganizationItem } from '@/lib/api'

/** Lignes cochées sur le total de toutes les checklists de l'item. */
export function checklistProgress(checklists: Checklist[] | undefined): ChecklistProgress {
  let done = 0
  let total = 0
  for (const checklist of checklists ?? []) {
    for (const entry of checklist.entries ?? []) {
      total += 1
      if (entry.checked) done += 1
    }
  }
  return { done, total }
}

/** Progression affichée dans les vues : celle du serveur, sinon recalculée depuis l'item. */
export function itemChecklistProgress(item: OrganizationItem): ChecklistProgress {
  if (item.checklists) return checklistProgress(item.checklists)
  return item.checklistProgress ?? { done: 0, total: 0 }
}

/**
 * Copie pour un nouvel item (modèle, occurrence suivante) : mêmes noms et lignes, décochées et
 * sans identifiant, que le serveur attribue à l'enregistrement.
 */
export const copyChecklists = (checklists: Checklist[] | undefined): Checklist[] =>
  (checklists ?? []).map((checklist) => ({
    id: '',
    name: checklist.name,
    entries: (checklist.entries ?? []).map((entry) => ({
      id: '',
      text: entry.text,
      checked: false,
    })),
  }))

/** Identifiant local, remplacé par celui du serveur au prochain enregistrement s'il est vide. */
export const localChecklistId = () => crypto.randomUUID()

/** Déplace l'élément d'indice `from` vers `to` dans une copie du tableau. */
export function move<T>(entries: T[], from: number, to: number): T[] {
  if (from === to || from < 0 || to < 0 || from >= entries.length || to >= entries.length)
    return entries
  const next = [...entries]
  const [moved] = next.splice(from, 1)
  next.splice(to, 0, moved!)
  return next
}
