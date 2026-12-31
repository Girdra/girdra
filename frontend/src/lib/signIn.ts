import { t } from '@/i18n'

/** Rules of the API (internal/account) recalled before sending. */
export const MIN_PASSWORD_LENGTH = 12

export type SignInMethod = 'password' | 'passkey' | 'oidc'

const STORAGE_KEY = 'girdra-sign-in-method'

/**
 * Last method used in this browser: avoids starting a provider again when the person has no account
 * there.
 */
export function rememberSignInMethod(method: SignInMethod): void {
  try {
    localStorage.setItem(STORAGE_KEY, method)
  } catch {
    // Storage refused by the browser: only a convenience is lost.
  }
}

export function lastSignInMethod(): string | null {
  try {
    return localStorage.getItem(STORAGE_KEY)
  } catch {
    return null
  }
}

/** Problem of a new password, empty if it can be sent. */
export function newPasswordProblem(password: string, confirmation: string): string {
  if ([...password].length < MIN_PASSWORD_LENGTH) {
    return t('password.tooShort', { number: MIN_PASSWORD_LENGTH })
  }
  if (password !== confirmation) return t('password.mismatch')
  return ''
}
