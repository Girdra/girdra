import type { HouseholdMember, HouseholdRole } from '@/types/api'

export type InvitableRole = Exclude<HouseholdRole, 'owner'>

/** Rôles proposés à l'invitation, avec ce qu'ils permettent. */
export const INVITABLE_ROLES: { value: InvitableRole; label: string; description: string }[] = [
  {
    value: 'admin',
    label: 'Administrateur',
    description: 'Gère les utilisateurs, les workspaces et leurs accès.',
  },
  {
    value: 'member',
    label: 'Membre',
    description: 'Voit et modifie ce qui lui est partagé.',
  },
  {
    value: 'reader',
    label: 'Lecture seule',
    description: 'Consulte ce qui lui est partagé, sans rien modifier.',
  },
]

const ROLE_LABELS: Record<HouseholdRole, string> = {
  owner: 'Propriétaire',
  admin: 'Administrateur',
  member: 'Membre',
  reader: 'Lecture seule',
}

export const roleLabel = (role: HouseholdRole) => ROLE_LABELS[role]

/** État d'un membre en français : révoqué, invité (jamais connecté) ou actif. */
export function memberState(member: HouseholdMember): 'Accès retiré' | 'Invité' | 'Actif' {
  if (member.archivedAt) return 'Accès retiré'
  return member.status === 'invited' ? 'Invité' : 'Actif'
}

/** Ordre d'affichage : propriétaire, membres actifs, invitations, accès retirés. */
export function sortMembers(members: readonly HouseholdMember[]): HouseholdMember[] {
  const rank = (member: HouseholdMember) =>
    member.role === 'owner' ? 0 : member.archivedAt ? 3 : member.status === 'invited' ? 2 : 1
  return [...members].sort(
    (left, right) => rank(left) - rank(right) || left.name.localeCompare(right.name, 'fr'),
  )
}
