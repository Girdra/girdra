import type { RouteLocationNormalized, RouteLocationRaw } from 'vue-router'

import type { StatusKind } from '@/lib/statusKind'
import type { Tone } from '@/lib/tones'
import type { Connector, ConnectorStatus } from '@/types/api'
import { t } from '@/i18n'

/** Route of the connector list (Settings → Connectors). */
export const CONNECTORS_PATH = '/settings/connectors'

/** Provider shown in the list; each entry opens its own screen. */
export interface ConnectorProvider {
  /** `provider` value of the connectors in the API. */
  provider: string
  /** Historical address segment: `/parametres/connecteurs/<slug>` redirects to `path`. */
  slug: string
  /** Own screen of the connector; for a built-in app, it is a section of the app. */
  path: string
  name: string
  description: string
}

/**
 * Own screen of the GitHub connector, also the return address of the OAuth authorization. GitHub is
 * a built-in app: its connector is a section of the app (`/apps/github`).
 */
export const GITHUB_CONNECTOR_PATH = '/apps/github/connector'

export const CONNECTOR_PROVIDERS: readonly ConnectorProvider[] = [
  {
    provider: 'github',
    slug: 'github',
    path: GITHUB_CONNECTOR_PATH,
    name: 'GitHub',
    description: t('connector.github.description'),
  },
]

export function connectorPath(provider: ConnectorProvider): string {
  return provider.path
}

/**
 * The old address `/parametres/connecteurs/<slug>` opens the screen of the connector, with its
 * query.
 */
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
  active: t('connector.state.active'),
  pending: t('connector.state.pending'),
  error: t('connector.state.error'),
  revoked: t('connector.state.revoked'),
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

/** Summary of a provider for the list: the most worrying status wins. */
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
    label: status ? CONNECTOR_STATUS_LABEL[status] : t('connector.state.none'),
    ...CONNECTOR_STATUS_DISPLAY[key],
  }
}

/**
 * The GitHub OAuth return (`?github=choose|error`) used to target the list: an old authorization
 * still in progress therefore lands on the GitHub screen, with its query.
 */
export function legacyGitHubReturn(to: RouteLocationNormalized): RouteLocationRaw | true {
  if (typeof to.query.github !== 'string') return true
  return { path: GITHUB_CONNECTOR_PATH, query: to.query, replace: true }
}

const GITHUB_OAUTH_ERRORS: Record<string, string> = {
  access_denied: t('connector.oauthError.denied'),
  girdra_connector: t('connector.oauthError.connector'),
  github_connector_config: t('connector.oauthError.config'),
  github_callback_path: t('connector.oauthError.callbackPath'),
  github_callback_config: t('connector.oauthError.callbackDomain'),
  oauth_exchange: t('connector.oauthError.exchange'),
  github_user: t('connector.oauthError.user'),
  github_installation: t('connector.oauthError.installation'),
}

/** Message of the OAuth return `?github=error&githubValue=<code>`, or `''` without an error. */
export function githubOAuthErrorMessage(kind: unknown, code: unknown): string {
  if (kind !== 'error') return ''
  const key = typeof code === 'string' ? code : ''
  return t('connector.oauthError.message', {
    reason:
      GITHUB_OAUTH_ERRORS[key] ??
      (key ? t('connector.oauthError.other', { code: key }) : t('connector.oauthError.unknown')),
  })
}
