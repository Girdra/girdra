/**
 * Adresse de retour d'une connexion OIDC d'application : uniquement le chemin
 * d'autorisation de Girdra, sur la même origine, sans fragment. Toute autre
 * valeur est ignorée (jamais de redirection ouverte).
 */
export function oidcReturnTarget(value: unknown, origin = window.location.origin): string {
  if (typeof value !== 'string' || !value.startsWith('/') || value.startsWith('//')) return ''
  try {
    const parsed = new URL(value, origin)
    if (parsed.origin !== origin || parsed.pathname !== '/oauth/oidc/authorize' || parsed.hash) {
      return ''
    }
    return parsed.pathname + parsed.search
  } catch {
    return ''
  }
}
