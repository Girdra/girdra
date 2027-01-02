/**
 * Cloudflare Turnstile, the optional anti-spam challenge of the request form of the portal. The
 * script comes from Cloudflare and is only loaded when the portal has a site key; the page that
 * loads it is the only one whose content security policy allows that origin.
 */
export interface TurnstileApi {
  render(
    element: HTMLElement,
    options: {
      sitekey: string
      callback: (token: string) => void
      'expired-callback': () => void
      'error-callback': () => void
    },
  ): string
  reset(widgetId?: string): void
  remove(widgetId?: string): void
}

declare global {
  interface Window {
    turnstile?: TurnstileApi
  }
}

const SCRIPT = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit'
let loading: Promise<TurnstileApi> | undefined

/** Loads the script of the challenge once. It rejects when the script cannot be loaded. */
export function loadTurnstile(): Promise<TurnstileApi> {
  if (window.turnstile) return Promise.resolve(window.turnstile)
  loading ??= new Promise<TurnstileApi>((resolve, reject) => {
    const script = document.createElement('script')
    script.src = SCRIPT
    script.async = true
    script.onload = () =>
      window.turnstile ? resolve(window.turnstile) : reject(new Error('turnstile missing'))
    script.onerror = () => {
      loading = undefined
      reject(new Error('turnstile blocked'))
    }
    document.head.appendChild(script)
  })
  return loading
}
