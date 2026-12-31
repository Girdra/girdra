import { clsx, type ClassValue } from 'clsx'
import { twMerge } from 'tailwind-merge'

export function runViewTransition(update: () => void) {
  const transition = (
    document as Document & {
      startViewTransition?: (callback: () => void) => unknown
    }
  ).startViewTransition
  if (transition) transition.call(document, update)
  else update()
}

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}
export function euros(cents: number) {
  return new Intl.NumberFormat('fr-FR', { style: 'currency', currency: 'EUR' }).format(cents / 100)
}
export function toCents(eurosValue: number | string) {
  return Math.round(Number(eurosValue) * 100)
}
export function money(cents: number, currency: string) {
  return new Intl.NumberFormat('fr-FR', { style: 'currency', currency }).format(cents / 100)
}
export function dateTime(iso: string) {
  return new Date(iso).toLocaleString('fr-FR', { dateStyle: 'short', timeStyle: 'short' })
}
export function variancePresentation(variance: number) {
  return variance <= 0
    ? { favorable: true, label: `${euros(Math.abs(variance))} sous le budget` }
    : { favorable: false, label: `${euros(variance)} au-dessus du budget` }
}
