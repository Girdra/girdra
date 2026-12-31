import type { Component } from 'vue'
import {
  BookOpen,
  Boxes,
  Briefcase,
  Building2,
  Car,
  Code,
  Folder,
  Hammer,
  Heart,
  Home,
  Layers3,
  Leaf,
  List,
  Palette,
  ShoppingCart,
  Users,
  Wallet,
  Wrench,
} from '@lucide/vue'

export type HierarchyKind = 'space' | 'folder' | 'list'

/** Icons offered for spaces, folders and lists; the stored value is the kebab-case name. */
export const HIERARCHY_ICONS: Array<{ name: string; label: string; component: Component }> = [
  { name: 'home', label: 'Maison', component: Home },
  { name: 'briefcase', label: 'Mallette', component: Briefcase },
  { name: 'code', label: 'Code', component: Code },
  { name: 'users', label: 'Équipe', component: Users },
  { name: 'building-2', label: 'Immeuble', component: Building2 },
  { name: 'car', label: 'Voiture', component: Car },
  { name: 'leaf', label: 'Feuille', component: Leaf },
  { name: 'heart', label: 'Cœur', component: Heart },
  { name: 'shopping-cart', label: 'Panier', component: ShoppingCart },
  { name: 'wallet', label: 'Portefeuille', component: Wallet },
  { name: 'wrench', label: 'Clé', component: Wrench },
  { name: 'hammer', label: 'Marteau', component: Hammer },
  { name: 'book-open', label: 'Livre', component: BookOpen },
  { name: 'boxes', label: 'Caisses', component: Boxes },
  { name: 'palette', label: 'Palette', component: Palette },
]

/** Named colors are stored as plain tokens so the palette can change without a migration. */
export const HIERARCHY_COLORS: Array<{ name: string; label: string; value: string }> = [
  { name: 'blue', label: 'Bleu', value: '#3b82f6' },
  { name: 'green', label: 'Vert', value: '#16a34a' },
  { name: 'teal', label: 'Turquoise', value: '#0d9488' },
  { name: 'orange', label: 'Orange', value: '#ea580c' },
  { name: 'red', label: 'Rouge', value: '#dc2626' },
  { name: 'pink', label: 'Rose', value: '#db2777' },
  { name: 'purple', label: 'Violet', value: '#7c3aed' },
  { name: 'gray', label: 'Gris', value: '#6b7280' },
]

const fallbackIcons: Record<HierarchyKind, Component> = {
  space: Layers3,
  folder: Folder,
  list: List,
}

export function hierarchyIcon(kind: HierarchyKind, icon: string | undefined): Component {
  return HIERARCHY_ICONS.find((entry) => entry.name === icon)?.component ?? fallbackIcons[kind]
}

/** CSS color of a stored color, or `undefined` when none or unknown. */
export function hierarchyColor(color: string | undefined): string | undefined {
  if (!color) return undefined
  if (/^#[0-9a-fA-F]{6}$/.test(color)) return color
  return HIERARCHY_COLORS.find((entry) => entry.name === color)?.value
}
