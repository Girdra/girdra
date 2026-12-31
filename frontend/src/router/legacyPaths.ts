import type { RouteRecordRaw } from 'vue-router'
import { legacyConnectorPath } from '@/lib/connectorCatalog'
import { legacyItemPath } from '@/lib/locations'

/**
 * Former addresses, still found in bookmarks, in notifications and emails already sent, and in
 * sign-ins started before an update. The router keeps the query and the hash of the visited address.
 */
const LEGACY_PATHS: Record<string, string> = {
  '/connexion': '/login',
  '/mot-de-passe': '/set-password',
  '/listes': '/lists',
  '/archives': '/archive',
  '/tableaux-de-bord': '/dashboards',
  '/options': '/settings',
  '/parametres': '/settings',
  '/parametres/compte': '/settings/account',
  '/parametres/automatisations': '/settings/automations',
  '/parametres/connecteurs': '/settings/connectors',
  '/parametres/types': '/settings/types',
  '/parametres/foyer': '/settings/members',
  '/parametres/utilisateurs': '/settings/members',
  '/parametres/applications': '/settings/applications',
  '/parametres/modeles': '/settings/templates',
  '/apps/github/connecteur': '/apps/github/connector',
  '/apps/github/journal': '/apps/github/log',
  '/apps/calendrier': '/apps/calendar',
  '/github/pull-requests': '/apps/github/pull-requests',
}

export const legacyRoutes: RouteRecordRaw[] = [
  ...Object.entries(LEGACY_PATHS).map(([path, redirect]) => ({ path, redirect })),
  { path: '/espaces/:segments+', redirect: (to) => ({ name: 'list', params: to.params }) },
  // Still present in messages, calendars and GitHub autolinks.
  { path: '/hs/:publicId', redirect: (to) => legacyItemPath(String(to.params.publicId)) },
  // The screen of a connector lives in its app.
  { path: '/parametres/connecteurs/:slug', redirect: legacyConnectorPath },
]
