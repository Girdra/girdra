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
} from '@lucide/vue'
import type { ViewKind } from '@/lib/listViews'

/** Icons a view can wear; the stored value is the kebab-case name, matched by the API pattern. */
export const VIEW_ICONS: Array<{ name: string; label: string; component: Component }> = [
  { name: 'star', label: 'Étoile', component: Star },
  { name: 'flag', label: 'Drapeau', component: Flag },
  { name: 'bookmark', label: 'Signet', component: Bookmark },
  { name: 'zap', label: 'Éclair', component: Zap },
  { name: 'target', label: 'Cible', component: Target },
  { name: 'home', label: 'Maison', component: Home },
  { name: 'shopping-cart', label: 'Panier', component: ShoppingCart },
  { name: 'wallet', label: 'Portefeuille', component: Wallet },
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
