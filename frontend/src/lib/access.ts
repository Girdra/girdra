import type { AccessGrant, AccessLevel, AccessPermission, HouseholdMember } from '@/types/api'

/** Ce qu'un administrateur partage : un espace, un dossier, une liste, une vue ou un élément. */
export type ShareTarget = { level: AccessLevel; id: string; name: string }

export const PERMISSION_OPTIONS: { value: AccessPermission; label: string }[] = [
  { value: 'read', label: 'Lecture' },
  { value: 'edit', label: 'Modification' },
]

const LEVEL_NAMES: Record<AccessLevel, string> = {
  space: 'l’espace',
  folder: 'le dossier',
  list: 'la liste',
  item: 'l’élément',
  view: 'la vue',
}

export const permissionLabel = (permission: AccessPermission) =>
  permission === 'edit' ? 'Modification' : 'Lecture'

/** Ce que le partage ouvre, selon le niveau : les droits descendent dans l'arborescence. */
export function shareScopeText(level: AccessLevel): string {
  switch (level) {
    case 'space':
      return 'Le membre voit tout l’espace : ses dossiers, ses listes, leurs vues et leurs éléments.'
    case 'folder':
      return 'Le membre voit tout le dossier : ses listes, leurs vues et leurs éléments.'
    case 'list':
      return 'Le membre voit toute la liste, toutes ses vues et tous ses éléments.'
    case 'view':
      return 'Le membre voit cette vue seule, avec les éléments qu’elle affiche ; les autres vues de la liste restent masquées.'
    case 'item':
      return 'Le membre voit l’élément et ses sous-éléments ; les lignes parentes restent visibles, sans leur contenu, pour y accéder.'
  }
}

export const levelName = (level: AccessLevel) => LEVEL_NAMES[level]

/** Membres à qui l'on peut partager : ni administrateurs (ils voient déjà tout), ni révoqués. */
export function shareableMembers(members: readonly HouseholdMember[]): HouseholdMember[] {
  return members
    .filter(
      (member) => !member.archivedAt && (member.role === 'member' || member.role === 'reader'),
    )
    .sort((left, right) => left.name.localeCompare(right.name, 'fr'))
}

/** Partages directs d'abord, puis hérités ; par membre. */
export function sortGrants(grants: readonly AccessGrant[]): AccessGrant[] {
  return [...grants].sort(
    (left, right) =>
      Number(left.inherited) - Number(right.inherited) ||
      left.memberId.localeCompare(right.memberId),
  )
}

/** Un membre peut modifier ce que son droit ouvre ; un administrateur n'a pas de droit (tout). */
export const canEdit = (value: { access?: string } | null | undefined) =>
  !value?.access || value.access === 'edit'
