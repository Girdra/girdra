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
} from '@/components/icons'
import { t } from '@/i18n'

export type HierarchyKind = 'space' | 'folder' | 'list'

/** Icons offered for spaces, folders and lists; the stored value is the kebab-case name. */
export const HIERARCHY_ICONS: Array<{ name: string; label: string; component: Component }> = [
  { name: 'home', label: t('icon.home'), component: Home },
  { name: 'briefcase', label: t('icon.briefcase'), component: Briefcase },
  { name: 'code', label: t('icon.code'), component: Code },
  { name: 'users', label: t('icon.team'), component: Users },
  { name: 'building-2', label: t('icon.building'), component: Building2 },
  { name: 'car', label: t('icon.car'), component: Car },
  { name: 'leaf', label: t('icon.leaf'), component: Leaf },
  { name: 'heart', label: t('icon.heart'), component: Heart },
  { name: 'shopping-cart', label: t('icon.cart'), component: ShoppingCart },
  { name: 'wallet', label: t('icon.wallet'), component: Wallet },
  { name: 'wrench', label: t('icon.wrench'), component: Wrench },
  { name: 'hammer', label: t('icon.hammer'), component: Hammer },
  { name: 'book-open', label: t('icon.book'), component: BookOpen },
  { name: 'boxes', label: t('icon.boxes'), component: Boxes },
  { name: 'palette', label: t('icon.palette'), component: Palette },
]

/** Named colors are stored as plain tokens so the palette can change without a migration. */
export const HIERARCHY_COLORS: Array<{ name: string; label: string; value: string }> = [
  { name: 'blue', label: t('itemType.color.blue'), value: '#3b82f6' },
  { name: 'green', label: t('itemType.color.green'), value: '#16a34a' },
  { name: 'teal', label: t('itemType.color.teal'), value: '#0d9488' },
  { name: 'orange', label: t('itemType.color.orange'), value: '#ea580c' },
  { name: 'red', label: t('itemType.color.red'), value: '#dc2626' },
  { name: 'pink', label: t('itemType.color.pink'), value: '#db2777' },
  { name: 'purple', label: t('itemType.color.purple'), value: '#7c3aed' },
  { name: 'gray', label: t('itemType.color.gray'), value: '#6b7280' },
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
