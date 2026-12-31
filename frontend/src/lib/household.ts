import type { HouseholdMember, HouseholdRole } from '@/types/api'
import { t } from '@/i18n'
import { compareText } from '@/i18n/format'

export type InvitableRole = Exclude<HouseholdRole, 'owner'>

/** Roles offered for an invitation, with what they allow. */
export const INVITABLE_ROLES: { value: InvitableRole; label: string; description: string }[] = [
  {
    value: 'admin',
    label: t('members.role.admin'),
    description: t('members.role.adminHint'),
  },
  {
    value: 'member',
    label: t('common.member'),
    description: t('members.role.memberHint'),
  },
  {
    value: 'reader',
    label: t('common.readOnly'),
    description: t('members.role.readerHint'),
  },
]

const ROLE_LABELS: Record<HouseholdRole, string> = {
  owner: t('members.role.owner'),
  admin: t('members.role.admin'),
  member: t('common.member'),
  reader: t('common.readOnly'),
}

export const roleLabel = (role: HouseholdRole) => ROLE_LABELS[role]

/** State of a member: removed, invited (never signed in) or active. */
export function memberState(member: HouseholdMember): string {
  if (member.archivedAt) return t('members.state.removed')
  return member.status === 'invited' ? t('members.state.invited') : t('statuses.group.active')
}

/** Display order: owner, active members, invitations, removed access. */
export function sortMembers(members: readonly HouseholdMember[]): HouseholdMember[] {
  const rank = (member: HouseholdMember) =>
    member.role === 'owner' ? 0 : member.archivedAt ? 3 : member.status === 'invited' ? 2 : 1
  return [...members].sort(
    (left, right) => rank(left) - rank(right) || compareText(left.name, right.name),
  )
}
