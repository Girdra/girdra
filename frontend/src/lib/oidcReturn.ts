/** Autorisation d'une application OIDC ou d'un client MCP. */
const AUTHORIZE_PATHS = new Set(['/oauth/oidc/authorize', '/oauth/authorize'])

/**
 * Adresse de retour d'une connexion demandée par une application : uniquement les
 * chemins d'autorisation de Girdra, sur la même origine, sans fragment. Toute autre
 * valeur est ignorée (jamais de redirection ouverte).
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
