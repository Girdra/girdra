import type { Component } from 'vue'
import { CalendarDays, GitPullRequest } from '@lucide/vue'

/**
 * Catalogue des apps intégrées : une app regroupe, à une adresse, l'écran d'un connecteur ou
 * d'un domaine et ses fonctionnalités. Elle ne stocke rien : elle lit les sources existantes
 * (connecteurs, projections). Seule la liste des apps épinglées dans le rail est persistée, par
 * utilisateur (`/api/v1/apps/preferences`).
 */
export type AppSection = { id: string; label: string; to: string }

export type AppDefinition = {
  /** Identifiant stable, persisté dans les épingles : ne jamais le renommer. */
  id: string
  name: string
  description: string
  icon: Component
  /** Adresse de l'app ; ses sections sont des sous-adresses. */
  to: string
  sections: AppSection[]
}

export const APPS: readonly AppDefinition[] = [
  {
    id: 'github',
    name: 'GitHub',
    description: 'Pull requests, issues synchronisées, Actions dans les listes et connecteur',
    icon: GitPullRequest,
    to: '/apps/github',
    sections: [
      { id: 'pull-requests', label: 'Pull requests', to: '/apps/github/pull-requests' },
      { id: 'journal', label: 'Journal', to: '/apps/github/journal' },
      { id: 'connecteur', label: 'Connecteur', to: '/apps/github/connecteur' },
    ],
  },
  {
    id: 'calendrier',
    name: 'Calendrier',
    description: 'Abonnement iCal privé aux échéances des listes choisies, avec rappels',
    icon: CalendarDays,
    to: '/apps/calendrier',
    sections: [],
  },
]

export function findApp(id: string): AppDefinition | undefined {
  return APPS.find((app) => app.id === id)
}

/** Apps épinglées connues, dans l'ordre des épingles ; les identifiants inconnus sont ignorés. */
export function pinnedApps(pinned: readonly string[]): AppDefinition[] {
  return pinned.flatMap((id) => {
    const app = findApp(id)
    return app ? [app] : []
  })
}

/** Ajoute l'app en fin de rail ou la retire, sans toucher aux autres épingles (même inconnues). */
export function togglePinned(pinned: readonly string[], id: string): string[] {
  return pinned.includes(id) ? pinned.filter((value) => value !== id) : [...pinned, id]
}
