import { getCurrentInstance, inject, onBeforeUnmount, onMounted, provide, watch } from 'vue'
import { WORKSPACE_CHANGED } from '@/composables/useWorkspace'
import { getAccessToken, refreshAccessToken } from '@/lib/api/client'

export type LiveResource =
  'workspace' | 'list' | 'item' | 'dashboard' | 'inbox' | 'budget' | 'github' | 'unknown'

const LIVE_RESOURCES: readonly LiveResource[] = [
  'workspace',
  'list',
  'item',
  'dashboard',
  'inbox',
  'budget',
  'github',
  'unknown',
]

/**
 * Les modèles GitHub (runs, jobs, checks, Pull Requests) changent à chaque étape d’un run :
 * seuls les écrans GitHub qui le demandent les reçoivent, sans recharger l’espace.
 */
const OPT_IN_RESOURCES: readonly LiveResource[] = ['github']

/** Contrat compact partagé avec le flux SSE. Les identifiants métier restent facultatifs. */
export interface LiveUpdateEvent {
  id?: string
  ownerId?: string
  workspaceId?: string
  listId?: string
  itemId?: string
  resource: LiveResource
  version?: number
  resync?: boolean
  /** La réplique de synchronisation a déjà publié l’état canonique de l’item localement. */
  stateApplied?: boolean
}

export const LIVE_UPDATE = 'girdra:live-update'
const LIVE_EVENTS_URL = '/api/v1/events'
const RECONNECT_DELAY_MS = 1000
const LIVE_CONTEXT = Symbol('girdra-live-context')

let controller: AbortController | null = null
let consumers = 0
let pending = false
let debounce: ReturnType<typeof setTimeout> | undefined
let lastEventID = ''

function parseEvent(data: string): LiveUpdateEvent | null {
  try {
    const value: unknown = JSON.parse(data)
    if (!value || typeof value !== 'object') return null
    const event = value as Partial<LiveUpdateEvent>
    const resource = String(event.resource)

    return {
      ...event,
      resource: (LIVE_RESOURCES as readonly string[]).includes(resource)
        ? (resource as LiveResource)
        : 'unknown',
    } as LiveUpdateEvent
  } catch {
    return null
  }
}

function announceWorkspaceRefresh() {
  if (pending) return
  pending = true
  debounce = setTimeout(() => {
    pending = false
    window.dispatchEvent(new Event(WORKSPACE_CHANGED))
  }, 80)
}

function announceInvalidation(data: string, id: string) {
  if (id) lastEventID = id
  const event = parseEvent(data)
  if (!event) return

  window.dispatchEvent(new CustomEvent<LiveUpdateEvent>(LIVE_UPDATE, { detail: event }))
  if (!OPT_IN_RESOURCES.includes(event.resource) && event.resource !== 'item')
    announceWorkspaceRefresh()
}

function announceResync(id: string) {
  if (id) lastEventID = id
  else lastEventID = ''
  window.dispatchEvent(
    new CustomEvent<LiveUpdateEvent>(LIVE_UPDATE, {
      detail: { resource: 'unknown', resync: true },
    }),
  )
  window.dispatchEvent(new Event(WORKSPACE_CHANGED))
}

async function consumeEventStream(response: Response, signal: AbortSignal) {
  if (!response.body) throw new Error('Flux live sans corps')

  const reader = response.body.getReader()
  const decoder = new TextDecoder()
  let buffer = ''
  let eventName = ''
  let eventID = ''
  let data: string[] = []

  const dispatch = () => {
    const payload = data.join('\n')
    if (eventName === 'resync') announceResync(eventID)
    else if (eventName === 'invalidate' || !eventName) announceInvalidation(payload, eventID)
    eventName = ''
    eventID = ''
    data = []
  }

  const consumeLine = (line: string) => {
    if (!line) {
      dispatch()
      return
    }
    if (line.startsWith(':')) return
    const separator = line.indexOf(':')
    const field = separator < 0 ? line : line.slice(0, separator)
    const value = separator < 0 ? '' : line.slice(separator + 1).replace(/^ /, '')
    if (field === 'event') eventName = value
    else if (field === 'id') eventID = value
    else if (field === 'data') data.push(value)
  }

  while (!signal.aborted) {
    const result = await reader.read()
    if (result.done) {
      buffer += decoder.decode()
      if (buffer) consumeLine(buffer)
      return
    }
    buffer += decoder.decode(result.value, { stream: true })
    const lines = buffer.split(/\r?\n/)
    buffer = lines.pop() ?? ''
    for (const line of lines) consumeLine(line)
  }
}

function waitForReconnect(signal: AbortSignal) {
  return new Promise<void>((resolve) => {
    const timer = setTimeout(resolve, RECONNECT_DELAY_MS)
    signal.addEventListener(
      'abort',
      () => {
        clearTimeout(timer)
        resolve()
      },
      { once: true },
    )
  })
}

async function runStream(signal: AbortSignal) {
  while (!signal.aborted) {
    try {
      if (!getAccessToken() && !(await refreshAccessToken())) throw new Error('Session absente')
      const token = getAccessToken()
      const headers = new Headers({ Accept: 'text/event-stream' })
      if (token) headers.set('Authorization', `Bearer ${token}`)
      if (lastEventID) headers.set('Last-Event-ID', lastEventID)

      const response = await fetch(LIVE_EVENTS_URL, {
        headers,
        credentials: 'include',
        cache: 'no-store',
        signal,
      })
      if (response.status === 401) {
        if (await refreshAccessToken()) continue
        throw new Error('Flux live non authentifié')
      }
      if (!response.ok) throw new Error(`Flux live HTTP ${response.status}`)

      await consumeEventStream(response, signal)
      await waitForReconnect(signal)
    } catch {
      if (signal.aborted) return
      await waitForReconnect(signal)
    }
  }
}

function connect() {
  if (controller || typeof window === 'undefined') return
  if (
    import.meta.env.MODE === 'test' &&
    !(globalThis as typeof globalThis & { __GIRDRA_LIVE_TEST__?: boolean }).__GIRDRA_LIVE_TEST__
  )
    return

  controller = new AbortController()
  const current = controller
  void runStream(current.signal).finally(() => {
    if (controller !== current) return
    controller = null
    if (consumers > 0) connect()
  })
}

export interface LiveRefreshOptions {
  /** Ressources reçues en plus des ressources ordinaires, par exemple `github`. */
  include?: readonly LiveResource[]
  /** Ne reçoit que ces ressources (et les resynchronisations). */
  only?: readonly LiveResource[]
}

function wanted(event: LiveUpdateEvent, options: LiveRefreshOptions) {
  if (event.resync) return true
  if (options.only) return options.only.includes(event.resource)
  return (
    !OPT_IN_RESOURCES.includes(event.resource) || Boolean(options.include?.includes(event.resource))
  )
}

/** Abonne un écran à l’invalidation sans ouvrir une seconde connexion SSE. */
export function useLiveRefresh(
  callback: (event: LiveUpdateEvent) => void,
  options: LiveRefreshOptions = {},
) {
  if (typeof window === 'undefined' || !inject(LIVE_CONTEXT, false)) return

  const instance = getCurrentInstance()
  const listener = (event: Event) => {
    const element = instance?.proxy?.$el
    if (
      instance?.isUnmounted ||
      (element instanceof Element && !document.documentElement.contains(element))
    )
      return

    const detail = (event as CustomEvent<LiveUpdateEvent>).detail
    if (detail && wanted(detail, options)) callback(detail)
  }
  window.addEventListener(LIVE_UPDATE, listener)
  onBeforeUnmount(() => window.removeEventListener(LIVE_UPDATE, listener))
}

/** Une connexion fetch-SSE legacy par onglet, détenue par AppShell. */
export function useLiveUpdates(options: { enabled?: () => boolean } = {}) {
  provide(LIVE_CONTEXT, true)

  let active = false
  let initialized = options.enabled === undefined
  const acquire = () => {
    if (typeof window === 'undefined' || active) return
    active = true
    consumers += 1
    connect()
  }
  const release = () => {
    if (!active) return
    active = false
    consumers = Math.max(0, consumers - 1)
    if (consumers === 0) {
      controller?.abort()
      controller = null
      clearTimeout(debounce)
      pending = false
      lastEventID = ''
    }
  }
  const applyEnabled = (enabled: boolean) => {
    if (!initialized) return
    if (enabled) acquire()
    else release()
  }
  const stopWatching = watch(() => options.enabled?.() ?? true, applyEnabled)

  const enabledOption = options.enabled
  if (enabledOption) {
    onMounted(() => {
      initialized = true
      applyEnabled(enabledOption())
    })
  } else {
    acquire()
  }

  onBeforeUnmount(() => {
    stopWatching()
    release()
  })
}
