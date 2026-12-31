import { describe, expect, it } from 'vitest'
import type { RouteLocationNormalized } from 'vue-router'

import type { Connector } from '@/types/api'
import {
  CONNECTOR_PROVIDERS,
  connectorPath,
  connectorProviderBySlug,
  githubOAuthErrorMessage,
  legacyConnectorPath,
  legacyGitHubReturn,
  summarizeConnectors,
} from './connectorCatalog'

const github = CONNECTOR_PROVIDERS[0]!

const connector = (extra: Partial<Connector> = {}): Connector => ({
  id: 'c1',
  ownerId: 'u1',
  type: 'github',
  provider: 'github',
  scope: 'user',
  status: 'active',
  config: {},
  credentialsConfigured: [],
  version: 1,
  createdAt: '2026-11-21T00:00:00Z',
  updatedAt: '2026-11-21T00:00:00Z',
  ...extra,
})

const route = (query: Record<string, string>) => ({ query }) as unknown as RouteLocationNormalized

describe('connectorCatalog', () => {
  it('opens each connector on its own screen', () => {
    expect(connectorPath(github)).toBe('/apps/github/connector')
    expect(connectorProviderBySlug('github')).toBe(github)
    expect(connectorProviderBySlug('inconnu')).toBeUndefined()
  })

  it('sums up a provider without a connector', () => {
    expect(summarizeConnectors(github, [])).toMatchObject({
      count: 0,
      status: 'none',
      label: 'Not configured',
    })
  })

  it('shows the most worrying status first and ignores the other providers', () => {
    const summary = summarizeConnectors(github, [
      connector({ id: 'a', status: 'active' }),
      connector({ id: 'b', status: 'error' }),
      connector({ id: 'c', status: 'pending' }),
      connector({ id: 'd', provider: 'autre', status: 'revoked' }),
      connector({ id: 'e', status: 'revoked', archivedAt: '2026-11-20T00:00:00Z' }),
    ])
    expect(summary).toMatchObject({ count: 3, status: 'error', label: 'Error', tone: 'red' })
  })

  it('sends an old OAuth return to the GitHub screen and keeps the query', () => {
    expect(legacyGitHubReturn(route({}))).toBe(true)
    expect(legacyGitHubReturn(route({ github: 'choose', githubValue: 'c1' }))).toEqual({
      path: '/apps/github/connector',
      query: { github: 'choose', githubValue: 'c1' },
      replace: true,
    })
    expect(legacyGitHubReturn(route({ github: 'reconnected', githubValue: 'c1' }))).toMatchObject({
      path: '/apps/github/connector',
    })
  })

  it('redirects the former address of a connector to its screen and keeps the query', () => {
    const legacy = (slug: string, query: Record<string, string> = {}) =>
      legacyConnectorPath({ params: { slug }, query } as unknown as RouteLocationNormalized)
    expect(legacy('github', { github: 'choose', githubValue: 'c1' })).toEqual({
      path: '/apps/github/connector',
      query: { github: 'choose', githubValue: 'c1' },
    })
    expect(legacy('inconnu')).toEqual({ path: '/settings/connectors' })
  })

  it('translates the errors of the OAuth return', () => {
    expect(githubOAuthErrorMessage('choose', 'c1')).toBe('')
    expect(githubOAuthErrorMessage('error', 'oauth_exchange')).toContain('authorization code')
    expect(githubOAuthErrorMessage('error', 'strange')).toContain('strange')
    expect(githubOAuthErrorMessage('error', undefined)).toContain('unknown error')
  })
})
