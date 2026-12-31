import type { Person } from '@/lib/people'
import type { HouseholdMember } from '@/types/api'

/** Identifiant d'assignation du propriétaire, qui n'a pas de fiche de membre. */
export const OWNER_ASSIGNEE = 'owner'
/** Valeur de filtre « moi » : la personne qui lit la vue (« Assigné à moi »). */
export const ASSIGNEE_ME = 'me'

/** Identifiant d'assignation de la personne connectée : sa fiche de membre, ou le propriétaire. */
export const assigneeIdOf = (user: { memberId?: string } | null | undefined) =>
  user ? user.memberId || OWNER_ASSIGNEE : ''

/** Membres qu'on peut assigner : actifs ou invités, jamais révoqués ; le propriétaire en tête. */
export function assignableMembers(members: readonly HouseholdMember[]): HouseholdMember[] {
  return members
    .filter((member) => !member.archivedAt && member.id)
    .sort(
      (left, right) =>
        Number(right.role === 'owner') - Number(left.role === 'owner') ||
        left.name.localeCompare(right.name, 'fr'),
    )
}

/** Personnes assignées, dans l'ordre de l'élément ; un membre inconnu est ignoré. */
export function assigneePeople(
  ids: readonly string[] | undefined,
  members: readonly HouseholdMember[],
): Person[] {
  return (ids ?? []).flatMap((id) => {
    const member = members.find((candidate) => candidate.id === id)
    return member ? [{ name: member.name, ...(member.picture ? { src: member.picture } : {}) }] : []
  })
}

/** Ajoute ou retire une personne assignée. */
export function toggleAssignee(ids: readonly string[] | undefined, id: string): string[] {
  const current = [...(ids ?? [])]
  return current.includes(id) ? current.filter((entry) => entry !== id) : [...current, id]
}

/** Libellé d'une valeur du filtre « Assigné à ». */
export function assigneeLabel(id: string, members: readonly HouseholdMember[]): string {
  if (id === ASSIGNEE_ME) return 'moi'
  return members.find((member) => member.id === id)?.name ?? 'Membre retiré'
}

/** L'élément est-il assigné à l'une des personnes choisies (`me` : la personne connectée) ? */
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
