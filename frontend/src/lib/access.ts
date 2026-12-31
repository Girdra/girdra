import type { AccessGrant, AccessLevel, AccessPermission, HouseholdMember } from '@/types/api'
import { t } from '@/i18n'
import { compareText } from '@/i18n/format'

/** What an administrator shares: a space, a folder, a list, a view or an item. */
export type ShareTarget = { level: AccessLevel; id: string; name: string }

export const PERMISSION_OPTIONS: { value: AccessPermission; label: string }[] = [
  { value: 'read', label: t('access.read') },
  { value: 'edit', label: t('access.write') },
]

export const permissionLabel = (permission: AccessPermission) =>
  permission === 'edit' ? t('access.write') : t('access.read')

/** What sharing opens, depending on the level: the rights go down the tree. */
export function shareScopeText(level: AccessLevel): string {
  switch (level) {
    case 'space':
      return t('access.scope.space')
    case 'folder':
      return t('access.scope.folder')
    case 'list':
      return t('access.scope.list')
    case 'view':
      return t('access.scope.view')
    case 'item':
      return t('access.scope.item')
  }
}

/**
 * Members with whom something can be shared: neither administrators (they already see everything)
 * nor revoked members.
 */
export function shareableMembers(members: readonly HouseholdMember[]): HouseholdMember[] {
  return members
    .filter(
      (member) => !member.archivedAt && (member.role === 'member' || member.role === 'reader'),
    )
    .sort((left, right) => compareText(left.name, right.name))
}

/** Direct shares first, then inherited ones; by member. */
export function sortGrants(grants: readonly AccessGrant[]): AccessGrant[] {
  return [...grants].sort(
    (left, right) =>
      Number(left.inherited) - Number(right.inherited) ||
      left.memberId.localeCompare(right.memberId),
  )
}

/** A member can change what their right opens; an administrator has no right set (everything). */
export const canEdit = (value: { access?: string } | null | undefined) =>
  !value?.access || value.access === 'edit'
