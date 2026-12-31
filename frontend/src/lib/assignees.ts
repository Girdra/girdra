import type { Person } from '@/lib/people'
import type { HouseholdMember } from '@/types/api'
import { t } from '@/i18n'
import { compareText } from '@/i18n/format'

/** Assignment id of the owner, who has no member record. */
export const OWNER_ASSIGNEE = 'owner'
/** Filter value “me”: the person who reads the view (“Assigned to me”). */
export const ASSIGNEE_ME = 'me'

/** Assignment id of the signed-in person: their member record, or the owner. */
export const assigneeIdOf = (user: { memberId?: string } | null | undefined) =>
  user ? user.memberId || OWNER_ASSIGNEE : ''

/** Members who can be assigned: active or invited, never revoked; the owner first. */
export function assignableMembers(members: readonly HouseholdMember[]): HouseholdMember[] {
  return members
    .filter((member) => !member.archivedAt && member.id)
    .sort(
      (left, right) =>
        Number(right.role === 'owner') - Number(left.role === 'owner') ||
        compareText(left.name, right.name),
    )
}

/** Assigned people, in the order of the item; an unknown member is ignored. */
export function assigneePeople(
  ids: readonly string[] | undefined,
  members: readonly HouseholdMember[],
): Person[] {
  return (ids ?? []).flatMap((id) => {
    const member = members.find((candidate) => candidate.id === id)
    return member ? [{ name: member.name, ...(member.picture ? { src: member.picture } : {}) }] : []
  })
}

/** Adds or removes an assigned person. */
export function toggleAssignee(ids: readonly string[] | undefined, id: string): string[] {
  const current = [...(ids ?? [])]
  return current.includes(id) ? current.filter((entry) => entry !== id) : [...current, id]
}

/** Label of a value of the “Assigned to” filter. */
export function assigneeLabel(id: string, members: readonly HouseholdMember[]): string {
  if (id === ASSIGNEE_ME) return t('assignee.me')
  return members.find((member) => member.id === id)?.name ?? t('share.removedMember')
}

/** Is the item assigned to one of the chosen people (`me`: the signed-in person)? */
export function matchesAssignees(
  assignees: readonly string[] | undefined,
  operator: string,
  values: readonly string[],
  me: string,
): boolean {
  const ids = assignees ?? []
  if (operator === 'empty') return ids.length === 0
  if (operator === 'not-empty') return ids.length > 0
  return values.some((value) => {
    const id = value === ASSIGNEE_ME ? me : value
    return Boolean(id) && ids.includes(id)
  })
}
