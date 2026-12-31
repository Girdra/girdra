import { clsx, type ClassValue } from 'clsx'
import { twMerge } from 'tailwind-merge'
import { t } from '@/i18n'
import { formatAmount, formatDate } from '@/i18n/format'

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
  return formatAmount(cents)
}
export function toCents(eurosValue: number | string) {
  return Math.round(Number(eurosValue) * 100)
}
export function money(cents: number, currency: string) {
  return formatAmount(cents, currency)
}
export function dateTime(iso: string) {
  return formatDate(iso, { dateStyle: 'short', timeStyle: 'short' })
}
export function variancePresentation(variance: number) {
  return variance <= 0
    ? { favorable: true, label: t('budget.under', { amount: euros(Math.abs(variance)) }) }
    : { favorable: false, label: t('budget.over', { amount: euros(variance) }) }
}
