import { describe, expect, it } from 'vitest'
import { parseOIDCAuthorizeRequest } from './oidcAuthorizeRequest'

describe('parseOIDCAuthorizeRequest', () => {
  it('extrait les paramètres OIDC utiles sans retourner les valeurs éphémères', () => {
    const result = parseOIDCAuthorizeRequest(
      'https://girdra.example/oauth/oidc/authorize?client_id=app%3Aagenda&client_name=Agenda&redirect_uri=https%3A%2F%2Fagenda.example%2Fcallback&response_type=code&scope=openid%20profile&code_challenge_method=S256&code_challenge=secret-challenge&state=secret-state&vendor_hint=ignored',
    )

    expect(result).toEqual({
      key: 'agenda',
      clientId: 'app:agenda',
      redirectUri: 'https://agenda.example/callback',
      responseType: 'code',
      scopes: ['openid', 'profile'],
      codeChallengeMethod: 'S256',
      name: 'Agenda',
      ignoredParameters: ['vendor_hint'],
    })
    expect(JSON.stringify(result)).not.toContain('secret')
  })

  it.each([
    'http://girdra.example/authorize?client_id=app:agenda&redirect_uri=https://app.example/cb&response_type=code&scope=openid&code_challenge_method=S256',
    'https://girdra.example/authorize?client_id=app:girdra&redirect_uri=https://app.example/cb&response_type=code&scope=openid&code_challenge_method=S256',
    'https://girdra.example/authorize?client_id=app:agenda&redirect_uri=http://app.example/cb&response_type=code&scope=openid&code_challenge_method=S256',
    'https://girdra.example/authorize?client_id=app:agenda&redirect_uri=https://app.example/cb&response_type=token&scope=openid&code_challenge_method=S256',
    'https://girdra.example/authorize?client_id=app:agenda&redirect_uri=https://app.example/cb&response_type=code&scope=profile&code_challenge_method=S256',
    'https://girdra.example/authorize?client_id=app:agenda&redirect_uri=https://app.example/cb&response_type=code&scope=openid&code_challenge_method=plain',
    'https://girdra.example/authorize?client_id=app:agenda&redirect_uri=https://app.example/cb&response_type=code&scope=openid&code_challenge_method=S256',
    'https://girdra.example/authorize?client_id=app:agenda&client_id=app:other&redirect_uri=https://app.example/cb&response_type=code&scope=openid&code_challenge_method=S256',
  ])('refuse une URL invalide ou un protocole non pris en charge: %s', (url) => {
    expect(() => parseOIDCAuthorizeRequest(url)).toThrow()
  })

  it('autorise les callbacks HTTP loopback pour le développement local', () => {
    expect(
      parseOIDCAuthorizeRequest(
        'https://girdra.example/authorize?client_id=app:agenda&redirect_uri=http%3A%2F%2Flocalhost%3A3000%2Fcallback&response_type=code&scope=openid&code_challenge_method=S256&code_challenge=challenge',
      ).redirectUri,
    ).toBe('http://localhost:3000/callback')
  })
})
