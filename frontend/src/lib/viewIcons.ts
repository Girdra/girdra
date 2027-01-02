import type { Component } from 'vue'
import {
  Bookmark,
  Calendar,
  Flag,
  Home,
  Kanban,
  LayoutGrid,
  List,
  ShoppingCart,
  Star,
  Table,
  Target,
  Wallet,
  Zap,
} from '@/components/icons'
import type { ViewKind } from '@/lib/listViews'
import { t } from '@/i18n'

/** Icons a view can wear; the stored value is the kebab-case name, matched by the API pattern. */
export const VIEW_ICONS: Array<{ name: string; label: string; component: Component }> = [
  { name: 'star', label: t('icon.star'), component: Star },
  { name: 'flag', label: t('icon.flag'), component: Flag },
  { name: 'bookmark', label: t('icon.bookmark'), component: Bookmark },
  { name: 'zap', label: t('icon.lightning'), component: Zap },
  { name: 'target', label: t('icon.target'), component: Target },
  { name: 'home', label: t('icon.home'), component: Home },
  { name: 'shopping-cart', label: t('icon.cart'), component: ShoppingCart },
  { name: 'wallet', label: t('icon.wallet'), component: Wallet },
]

const kindIcons: Record<ViewKind, Component> = {
  list: List,
  board: Kanban,
  table: Table,
  cards: LayoutGrid,
  calendar: Calendar,
}

export function viewIconComponent(kind: ViewKind, icon: string): Component {
  return VIEW_ICONS.find((entry) => entry.name === icon)?.component ?? kindIcons[kind]
}
