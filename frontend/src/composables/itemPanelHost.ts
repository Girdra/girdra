import { inject, onScopeDispose, provide, shallowRef, type ComputedRef, type Ref } from 'vue'
import type { ItemOpenMode, ListStatus, OrganizationField, OrganizationItem } from '@/lib/api'
import type { GirdraNotification } from '@/types/api'
import type { useItemPanel } from '@/composables/useItemPanel'

export type ItemPanelSession = {
  panel: ReturnType<typeof useItemPanel>
  mode: ComputedRef<ItemOpenMode>
  statuses: ComputedRef<ListStatus[]>
  fields: ComputedRef<OrganizationField[]>
  types: ComputedRef<string[]>
  readonly: ComputedRef<boolean>
  crumbs: ComputedRef<{ label: string; to?: string }[]>
  position: ComputedRef<{ index: number; total: number }>
  notifications: Ref<GirdraNotification[]>
  choices: () => OrganizationItem[]
  navigate: (delta: -1 | 1) => void
  addChild: (title: string) => Promise<boolean>
  restore: () => Promise<void>
  chooseParent: (id: string) => Promise<void>
  dispose: () => void
}

export function provideItemPanelHost() {
  const session = shallowRef<ItemPanelSession | null>(null)
  const host = {
    session,
    activate(next: ItemPanelSession) {
      if (session.value === next) return
      const previous = session.value
      session.value = next
      previous?.dispose()
    },
    clear(current: ItemPanelSession) {
      if (session.value === current) session.value = null
    },
    reset() {
      const current = session.value
      session.value = null
      current?.dispose()
    },
  }
  onScopeDispose(() => host.reset())
  provide('item-panel-host', host)
  return host
}

export function useItemPanelHost() {
  return inject<ReturnType<typeof provideItemPanelHost> | null>('item-panel-host', null)
}
