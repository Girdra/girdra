import { describe, expect, it } from 'vitest'
import { oidcReturnTarget } from './oidcReturn'

const origin = 'https://girdra.example'

describe('oidcReturnTarget', () => {
  it('garde le chemin d’autorisation OIDC avec sa requête', () => {
    const value = '/oauth/oidc/authorize?client_id=app%3Achores&state=abc'
    expect(oidcReturnTarget(value, origin)).toBe(value)
  })

  it('garde l’autorisation d’un client MCP', () => {
    // Sans fournisseur OIDC, cette autorisation passe aussi par la page de connexion.
    const value = '/oauth/authorize?client_id=x&state=abc'
    expect(oidcReturnTarget(value, origin)).toBe(value)
  })

  it.each([
    undefined,
    '',
    'https://evil.example/oauth/oidc/authorize',
    '//evil.example/oauth/oidc/authorize',
    '/oauth/token',
    '/oauth/authorize/../../parametres',
    '/parametres',
    '/oauth/oidc/authorize?a=b#fragment',
  ])('refuse %s', (value) => {
    expect(oidcReturnTarget(value, origin)).toBe('')
  })
})
