import type { Checklist, ChecklistProgress, OrganizationItem } from '@/lib/api'

/** Checked lines out of the total of all the checklists of the item. */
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

/** Progress shown in the views: that of the server, otherwise computed from the item. */
export function itemChecklistProgress(item: OrganizationItem): ChecklistProgress {
  if (item.checklists) return checklistProgress(item.checklists)
  return item.checklistProgress ?? { done: 0, total: 0 }
}

/**
 * Copy for a new item (template, next occurrence): same names and lines, unchecked and without ids,
 * which the server gives on save.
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

/** Local id, replaced by that of the server on the next save if it is empty. */
export const localChecklistId = () => crypto.randomUUID()

/** Moves the element from index `from` to `to` in a copy of the array. */
export function move<T>(entries: T[], from: number, to: number): T[] {
  if (from === to || from < 0 || to < 0 || from >= entries.length || to >= entries.length)
    return entries
  const next = [...entries]
  const [moved] = next.splice(from, 1)
  next.splice(to, 0, moved!)
  return next
}
