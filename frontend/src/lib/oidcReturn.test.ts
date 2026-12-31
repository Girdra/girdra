import { describe, expect, it } from 'vitest'
import { oidcReturnTarget } from './oidcReturn'

const origin = 'https://girdra.example'

describe('oidcReturnTarget', () => {
  it('keeps the OIDC authorization path with its query', () => {
    const value = '/oauth/oidc/authorize?client_id=app%3Achores&state=abc'
    expect(oidcReturnTarget(value, origin)).toBe(value)
  })

  it('keeps the authorization of an MCP client', () => {
    // Without an OIDC provider, this authorization also goes through the sign-in page.
    const value = '/oauth/authorize?client_id=x&state=abc'
    expect(oidcReturnTarget(value, origin)).toBe(value)
  })

  it.each([
    undefined,
    '',
    'https://evil.example/oauth/oidc/authorize',
    '//evil.example/oauth/oidc/authorize',
    '/oauth/token',
    '/oauth/authorize/../../settings',
    '/settings',
    '/oauth/oidc/authorize?a=b#fragment',
  ])('refuse %s', (value) => {
    expect(oidcReturnTarget(value, origin)).toBe('')
  })
})
