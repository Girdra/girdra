/** Règles de l'API (internal/account) rappelées avant l'envoi. */
export const MIN_PASSWORD_LENGTH = 12

export type SignInMethod = 'password' | 'passkey' | 'oidc'

const STORAGE_KEY = 'girdra-sign-in-method'

/** Dernier moyen utilisé sur ce navigateur : évite de relancer un fournisseur dont la personne n'a pas de compte. */
export function rememberSignInMethod(method: SignInMethod): void {
  try {
    localStorage.setItem(STORAGE_KEY, method)
  } catch {
    // Stockage refusé par le navigateur : simple confort perdu.
  }
}

export function lastSignInMethod(): string | null {
  try {
    return localStorage.getItem(STORAGE_KEY)
  } catch {
    return null
  }
}

/** Problème d'un nouveau mot de passe, vide s'il peut être envoyé. */
export function newPasswordProblem(password: string, confirmation: string): string {
  if ([...password].length < MIN_PASSWORD_LENGTH) {
    return `Le mot de passe doit contenir au moins ${MIN_PASSWORD_LENGTH} caractères.`
  }
  if (password !== confirmation) return 'Les deux mots de passe sont différents.'
  return ''
}
