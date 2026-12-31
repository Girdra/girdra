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
  it('ouvre chaque connecteur sur son écran dédié', () => {
    expect(connectorPath(github)).toBe('/apps/github/connecteur')
    expect(connectorProviderBySlug('github')).toBe(github)
    expect(connectorProviderBySlug('inconnu')).toBeUndefined()
  })

  it('résume un fournisseur sans connecteur', () => {
    expect(summarizeConnectors(github, [])).toMatchObject({
      count: 0,
      status: 'none',
      label: 'Non configuré',
    })
  })

  it('fait remonter le statut le plus préoccupant et ignore les autres fournisseurs', () => {
    const summary = summarizeConnectors(github, [
      connector({ id: 'a', status: 'active' }),
      connector({ id: 'b', status: 'error' }),
      connector({ id: 'c', status: 'pending' }),
      connector({ id: 'd', provider: 'autre', status: 'revoked' }),
      connector({ id: 'e', status: 'revoked', archivedAt: '2026-11-20T00:00:00Z' }),
    ])
    expect(summary).toMatchObject({ count: 3, status: 'error', label: 'En erreur', tone: 'red' })
  })

  it('renvoie un ancien retour OAuth vers l’écran GitHub en gardant la requête', () => {
    expect(legacyGitHubReturn(route({}))).toBe(true)
    expect(legacyGitHubReturn(route({ github: 'choose', githubValue: 'c1' }))).toEqual({
      path: '/apps/github/connecteur',
      query: { github: 'choose', githubValue: 'c1' },
      replace: true,
    })
    expect(legacyGitHubReturn(route({ github: 'reconnected', githubValue: 'c1' }))).toMatchObject({
      path: '/apps/github/connecteur',
    })
  })

  it('redirige l’ancienne adresse d’un connecteur vers son écran, requête conservée', () => {
    const legacy = (slug: string, query: Record<string, string> = {}) =>
      legacyConnectorPath({ params: { slug }, query } as unknown as RouteLocationNormalized)
    expect(legacy('github', { github: 'choose', githubValue: 'c1' })).toEqual({
      path: '/apps/github/connecteur',
      query: { github: 'choose', githubValue: 'c1' },
    })
    expect(legacy('inconnu')).toEqual({ path: '/parametres/connecteurs' })
  })

  it('traduit les erreurs du retour OAuth', () => {
    expect(githubOAuthErrorMessage('choose', 'c1')).toBe('')
    expect(githubOAuthErrorMessage('error', 'oauth_exchange')).toContain('échange du code')
    expect(githubOAuthErrorMessage('error', 'bizarre')).toContain('erreur bizarre')
    expect(githubOAuthErrorMessage('error', undefined)).toContain('erreur inconnue')
  })
})
