import type { AccessTokenResponse, ApiErrorBody, Attachment } from '@/types/api'

export const STALE_MESSAGE =
  'Ces données ont été modifiées ailleurs. Rechargez la liste puis réessayez.'

/** Message montré à la personne : jamais un code HTTP, une pile ou le texte brut d'un échec réseau. */
export function friendlyMessage(status: number, detail?: string): string {
  if (status === 0) return 'Connexion impossible. Vérifiez votre réseau, puis réessayez.'
  if (status === 401) return 'Votre session a expiré. Reconnectez-vous pour continuer.'
  if (status === 403) return 'Vous n’avez pas accès à cette ressource.'
  if (status === 404) return 'Introuvable : cet élément a peut-être été archivé ou supprimé.'
  if (status === 409) return STALE_MESSAGE
  if (status === 413) return 'Le fichier est trop volumineux.'
  if (status === 429) return 'Trop de demandes. Patientez un instant, puis réessayez.'
  if (status >= 500) return 'Le serveur a rencontré un problème. Réessayez dans un instant.'
  // 400 et 422 : le serveur dit ce qui ne va pas, sauf message générique de validation
  const generic = !detail || /^validation failed$/i.test(detail.trim())
  return generic
    ? 'Certaines informations ne sont pas valides. Vérifiez-les puis réessayez.'
    : detail
}

export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
  ) {
    super(message)
  }
}

/** Appels faits sans session : leur 401 est un refus d'identifiants, pas une session expirée. */
const ANONYMOUS_PATHS = [
  '/auth/session',
  '/auth/refresh',
  '/auth/methods',
  '/auth/password/',
  '/auth/passkeys/login/',
]
const isAnonymous = (path: string) =>
  ANONYMOUS_PATHS.some((entry) => (entry.endsWith('/') ? path.startsWith(entry) : path === entry))

let accessToken: string | null = null
let refreshInFlight: Promise<boolean> | null = null

export function getAccessToken(): string | null {
  return accessToken
}

async function readJSON<T>(response: Response): Promise<T | undefined> {
  const text = await response.text()
  if (!text.trim()) return undefined
  return JSON.parse(text) as T
}

export async function refreshAccessToken(): Promise<boolean> {
  if (refreshInFlight) return refreshInFlight
  const refresh = async () => {
    const response = await fetch('/api/auth/refresh', {
      method: 'POST',
      credentials: 'include',
      cache: 'no-store',
      headers: { 'Content-Type': 'application/json' },
    })
    if (!response.ok) return false
    const body = (await readJSON<AccessTokenResponse>(response)) ?? {}
    accessToken = body.accessToken ?? null
    return true
  }
  const crossTabRefresh =
    typeof navigator !== 'undefined' && navigator.locks
      ? navigator.locks.request('girdra-auth-refresh', refresh)
      : refresh()

  refreshInFlight = crossTabRefresh
    .catch(() => false)
    .finally(() => {
      refreshInFlight = null
    })
  return refreshInFlight
}

function authenticatedHeaders(init?: RequestInit): Headers {
  const headers = new Headers(init?.headers)
  if (init?.body !== undefined && !(init.body instanceof FormData)) {
    headers.set('Content-Type', 'application/json')
  }
  if (accessToken) headers.set('Authorization', `Bearer ${accessToken}`)
  return headers
}

async function checkedResponse(response: Response, path: string): Promise<Response> {
  if (response.ok) return response
  if (response.status === 401 && !isAnonymous(path)) {
    window.dispatchEvent(new Event('girdra-auth-required'))
  }
  const body = (await response.json().catch(() => ({}))) as ApiErrorBody
  throw new ApiError(friendlyMessage(response.status, body.detail ?? body.message), response.status)
}

/** Un échec réseau devient une `ApiError` de statut 0 avec un message lisible. */
async function send(path: string, init?: RequestInit): Promise<Response> {
  try {
    return await fetch(`/api${path}`, {
      credentials: 'include',
      cache: 'no-store',
      ...init,
      headers: authenticatedHeaders(init),
    })
  } catch {
    throw new ApiError(friendlyMessage(0), 0)
  }
}

export async function request<T>(path: string, init?: RequestInit, retried = false): Promise<T> {
  const response = await send(path, init)
  if (response.status === 401 && !retried && !isAnonymous(path)) {
    if (await refreshAccessToken()) return request<T>(path, init, true)
  }
  await checkedResponse(response, path)
  if (response.status === 204) return undefined as T
  return (await readJSON<T>(response)) as T
}

export async function upload<T = Attachment>(
  path: string,
  body: FormData,
  retried = false,
): Promise<T> {
  const init: RequestInit = { method: 'POST', body }
  const response = await send(path, init)
  if (response.status === 401 && !retried && (await refreshAccessToken())) {
    return upload<T>(path, body, true)
  }
  await checkedResponse(response, path)
  return (await readJSON<T>(response)) as T
}

export async function downloadBlob(path: string, retried = false): Promise<Blob> {
  const response = await send(path)
  if (response.status === 401 && !retried && (await refreshAccessToken())) {
    return downloadBlob(path, true)
  }
  await checkedResponse(response, path)
  return response.blob()
}

export function json(method: 'POST' | 'PUT', body?: unknown): RequestInit {
  return { method, ...(body === undefined ? {} : { body: JSON.stringify(body) }) }
}

export function query<T extends object>(values: T): string {
  const params = new URLSearchParams()
  for (const [key, value] of Object.entries(values)) {
    if (value !== undefined && value !== '') params.set(key, String(value))
  }
  const encoded = params.toString()
  return encoded ? `?${encoded}` : ''
}

export const version = (value: number) => ({ version: value })
