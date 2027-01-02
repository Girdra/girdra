import type { Component } from 'vue'
import { CalendarDays, GitPullRequest } from '@/components/icons'
import { t } from '@/i18n'

/**
 * Catalog of the built-in apps: an app gathers, at one address, the screen of a connector or a
 * domain and its features. It stores nothing: it reads the existing sources (connectors,
 * projections). Only the list of the apps pinned to the rail is stored, per member
 * (`/api/v1/apps/preferences`).
 */
export type AppSection = { id: string; label: string; to: string }

export type AppDefinition = {
  /** Stable id, stored in the pins: never rename it. */
  id: string
  name: string
  description: string
  icon: Component
  /** Address of the app; its sections are sub-addresses. */
  to: string
  sections: AppSection[]
}

export const APPS: readonly AppDefinition[] = [
  {
    id: 'github',
    name: 'GitHub',
    description: t('apps.github.description'),
    icon: GitPullRequest,
    to: '/apps/github',
    sections: [
      { id: 'pull-requests', label: 'Pull requests', to: '/apps/github/pull-requests' },
      { id: 'log', label: t('apps.github.log'), to: '/apps/github/log' },
      { id: 'connector', label: t('apps.github.connector'), to: '/apps/github/connector' },
    ],
  },
  {
    id: 'calendrier',
    name: t('apps.calendar.title'),
    description: t('apps.calendar.description'),
    icon: CalendarDays,
    to: '/apps/calendar',
    sections: [],
  },
]

export function findApp(id: string): AppDefinition | undefined {
  return APPS.find((app) => app.id === id)
}

/** Known pinned apps, in the order of the pins; unknown ids are ignored. */
export function pinnedApps(pinned: readonly string[]): AppDefinition[] {
  return pinned.flatMap((id) => {
    const app = findApp(id)
    return app ? [app] : []
  })
}

/**
 * Adds the app at the end of the rail or removes it, without touching the other pins (even unknown
 * ones).
 */
export function togglePinned(pinned: readonly string[], id: string): string[] {
  return pinned.includes(id) ? pinned.filter((value) => value !== id) : [...pinned, id]
}
