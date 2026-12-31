import type { RouteLocationNormalized, RouteLocationRaw } from 'vue-router'

import type { StatusKind } from '@/lib/statusKind'
import type { Tone } from '@/lib/tones'
import type { Connector, ConnectorStatus } from '@/types/api'

/** Route de la liste des connecteurs (Paramètres → Connecteurs). */
export const CONNECTORS_PATH = '/parametres/connecteurs'

/** Fournisseur affiché dans la liste ; chaque entrée ouvre son écran dédié. */
export interface ConnectorProvider {
  /** Valeur `provider` des connecteurs côté API. */
  provider: string
  /** Segment d'adresse historique : `/parametres/connecteurs/<slug>` redirige vers `path`. */
  slug: string
  /** Écran dédié du connecteur ; pour une app intégrée, c'est une section de l'app. */
  path: string
  name: string
  description: string
}

/**
 * Écran dédié du connecteur GitHub, aussi adresse de retour de l'autorisation OAuth. GitHub est
 * une app intégrée : son connecteur est une section de l'app (`/apps/github`).
 */
export const GITHUB_CONNECTOR_PATH = '/apps/github/connecteur'

export const CONNECTOR_PROVIDERS: readonly ConnectorProvider[] = [
  {
    provider: 'github',
    slug: 'github',
    path: GITHUB_CONNECTOR_PATH,
    name: 'GitHub',
    description: 'Issues et pull requests des dépôts autorisés, projetées dans vos listes.',
  },
]

export function connectorPath(provider: ConnectorProvider): string {
  return provider.path
}

/** L'ancienne adresse `/parametres/connecteurs/<slug>` ouvre l'écran dédié, requête conservée. */
export function legacyConnectorPath(
  to: Pick<RouteLocationNormalized, 'params' | 'query'>,
): RouteLocationRaw {
  const provider = connectorProviderBySlug(String(to.params.slug ?? ''))
  return provider ? { path: provider.path, query: to.query } : { path: CONNECTORS_PATH }
}

export function connectorProviderBySlug(slug: string): ConnectorProvider | undefined {
  return CONNECTOR_PROVIDERS.find((entry) => entry.slug === slug)
}

export const CONNECTOR_STATUS_LABEL: Record<ConnectorStatus, string> = {
  active: 'Connecté',
  pending: 'À connecter',
  error: 'En erreur',
  revoked: 'Révoqué',
}

export const CONNECTOR_STATUS_DISPLAY: Record<
  ConnectorStatus | 'none',
  { kind: StatusKind; tone: Tone }
> = {
  active: { kind: 'done', tone: 'green' },
  pending: { kind: 'todo', tone: 'amber' },
  error: { kind: 'blocked', tone: 'red' },
  revoked: { kind: 'later', tone: 'slate' },
  none: { kind: 'todo', tone: 'slate' },
}

/** Résumé d'un fournisseur pour la liste : le statut le plus préoccupant l'emporte. */
export interface ConnectorSummary {
  count: number
  status: ConnectorStatus | 'none'
  label: string
  kind: StatusKind
  tone: Tone
}

const STATUS_PRIORITY: ConnectorStatus[] = ['error', 'revoked', 'pending', 'active']

export function summarizeConnectors(
  provider: ConnectorProvider,
  connectors: readonly Connector[],
): ConnectorSummary {
  const own = connectors.filter(
    (value) => value.provider === provider.provider && !value.archivedAt,
  )
  const status = STATUS_PRIORITY.find((candidate) =>
    own.some((value) => value.status === candidate),
  )
  const key = status ?? 'none'
  return {
    count: own.length,
    status: key,
    label: status ? CONNECTOR_STATUS_LABEL[status] : 'Non configuré',
    ...CONNECTOR_STATUS_DISPLAY[key],
  }
}

/**
 * Le retour OAuth GitHub (`?github=choose|error`) visait la liste avant la refonte :
 * une ancienne autorisation en cours atterrit donc sur l'écran GitHub, requête conservée.
 */
export function legacyGitHubReturn(to: RouteLocationNormalized): RouteLocationRaw | true {
  if (typeof to.query.github !== 'string') return true
  return { path: GITHUB_CONNECTOR_PATH, query: to.query, replace: true }
}

const GITHUB_OAUTH_ERRORS: Record<string, string> = {
  access_denied: 'L’autorisation GitHub a été refusée.',
  girdra_connector: 'Le connecteur Girdra est introuvable ou n’a pas pu être enregistré.',
  github_connector_config: 'La configuration de l’application GitHub est incomplète.',
  github_callback_path: 'Le callback OAuth ne correspond pas à l’adresse attendue par Girdra.',
  github_callback_config: 'Le callback OAuth n’est pas autorisé pour ce domaine.',
  oauth_exchange: 'GitHub a refusé l’échange du code d’autorisation.',
  github_user: 'Le compte GitHub autorisé n’a pas pu être lu.',
  github_installation: 'Aucune installation de l’application GitHub n’est accessible.',
}

/** Message du retour OAuth `?github=error&githubValue=<code>`, ou `''` hors erreur. */
export function githubOAuthErrorMessage(kind: unknown, code: unknown): string {
  if (kind !== 'error') return ''
  const key = typeof code === 'string' ? code : ''
  return `Connexion GitHub impossible : ${GITHUB_OAUTH_ERRORS[key] ?? `erreur ${key || 'inconnue'}.`}`
}
