import type { ListStatus } from '@/lib/api'

/** Forme d'icône d'un statut : chacune se distingue sans la couleur. */
export type StatusKind = 'todo' | 'doing' | 'review' | 'done' | 'blocked' | 'later'

export const STATUS_KIND_LABEL: Record<StatusKind, string> = {
  todo: 'À faire',
  doing: 'En cours',
  review: 'En revue',
  done: 'Terminé',
  blocked: 'Bloqué',
  later: 'Plus tard',
}

/** Les statuts sont libres : le groupe donne la forme de base, le nom l'affine pour les statuts actifs. */
export function statusKind(group: ListStatus['group'] | 'unknown', name = ''): StatusKind {
  if (group === 'done') return 'done'
  if (group === 'closed') return 'later'
  const label = name.toLowerCase()
  if (/bloqu|blocked|attente|waiting/.test(label)) return 'blocked'
  if (/revue|review|valid/.test(label)) return 'review'
  if (/cours|doing|progress|démarr|demarr/.test(label)) return 'doing'
  if (/plus tard|later|backlog|someday/.test(label)) return 'later'
  return 'todo'
}
