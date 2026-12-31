/** Authorization of an OIDC application or an MCP client. */
const AUTHORIZE_PATHS = new Set(['/oauth/oidc/authorize', '/oauth/authorize'])

/**
 * Return address of a sign-in requested by an application: only the authorization paths of Girdra,
 * on the same origin, without a fragment. Any other value is ignored (never an open redirect).
 */
export function oidcReturnTarget(value: unknown, origin = window.location.origin): string {
  if (typeof value !== 'string' || !value.startsWith('/') || value.startsWith('//')) return ''
  try {
    const parsed = new URL(value, origin)
    if (parsed.origin !== origin || !AUTHORIZE_PATHS.has(parsed.pathname) || parsed.hash) {
      return ''
    }
    return parsed.pathname + parsed.search
  } catch {
    return ''
  }
}
