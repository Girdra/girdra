import type { Component, InjectionKey } from 'vue'
import { inject, provide } from 'vue'
import {
  AlertTriangle,
  Archive,
  Check,
  ChevronDown,
  ChevronRight,
  ChevronUp,
  EllipsisVertical,
  ExternalLink,
  Filter,
  Home,
  Pencil,
  Plus,
  RefreshCw,
  RotateCcw,
  Save,
  Search,
  Star,
} from '@/components/icons'

export type InjectedViewContext = Record<PropertyKey, any>

export const lucideComponents: Record<string, Component> = {
  AlertTriangle,
  Archive,
  Check,
  ChevronDown,
  ChevronRight,
  ChevronUp,
  EllipsisVertical,
  ExternalLink,
  Filter,
  Home,
  Pencil,
  Plus,
  RefreshCw,
  RotateCcw,
  Save,
  Search,
  Star,
}

export function provideViewContext(
  key: InjectionKey<InjectedViewContext>,
  context: InjectedViewContext,
) {
  provide(key, context)
}

export function createInjectedViewBindings<T extends Record<PropertyKey, any>>(
  localBindings: T,
  context: InjectedViewContext,
): T & InjectedViewContext {
  return new Proxy(localBindings, {
    get: (target, property) =>
      property in target ? target[property as keyof T] : context[property],
    set: (_target, property, value) => {
      context[property] = value
      return true
    },
    has: (target, property) => property in target || property in context,
    ownKeys: () => [...new Set([...Reflect.ownKeys(localBindings), ...Reflect.ownKeys(context)])],
    getOwnPropertyDescriptor: () => ({ configurable: true, enumerable: true }),
  }) as T & InjectedViewContext
}

export function useInjectedViewContext(key: InjectionKey<InjectedViewContext>) {
  const context = inject(key)
  if (!context) throw new Error('The injected view context is missing.')
  return context
}
