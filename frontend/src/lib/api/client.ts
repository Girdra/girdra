import type { AccessTokenResponse, ApiErrorBody, Attachment } from '@/types/api'
import { t } from '@/i18n'
import { translateApiError } from './messages'

export const STALE_MESSAGE = t('errors.conflict')

/**
 * Message shown to the person: never an HTTP code, a stack or the raw text of a network failure.
 */
export function friendlyMessage(
  status: number,
  detail?: string,
  code?: string,
  params: Record<string, string | number> = {},
): string {
  if (status === 0) return t('errors.network')
  if (status === 401) return t('errors.sessionExpired')
  if (status === 403) return t('errors.forbidden')
  if (status === 404) return t('errors.notFound')
  if (status === 409) return STALE_MESSAGE
  if (status === 413) return t('errors.fileTooLarge')
  if (status === 429) return t('errors.tooManyRequests')
  if (status >= 500) return t('errors.server')
  if (code) {
    const translated = translateApiError(code, params)
    if (translated !== undefined) return translated
  }
  // Unknown codes remain useful: the server detail is the English fallback.
  return detail?.trim() || t('errors.validation')
}

export class ApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
  ) {
    super(message)
  }
}

/**
 * Calls made without a session: their 401 is a refusal of the credentials, not an expired session.
 */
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
  throw new ApiError(
    friendlyMessage(response.status, body.detail ?? body.message, body.code, {
      ...body.params,
      ...(body.reason?.message && !body.params?.reason ? { reason: body.reason.message } : {}),
    }),
    response.status,
  )
}

/** A network failure becomes an `ApiError` with status 0 and a readable message. */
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
