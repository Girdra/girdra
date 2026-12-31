import type { Component } from 'vue'
import {
  ArrowLeft,
  CloudCheck,
  ArrowRight,
  Copy,
  Download,
  FileStack,
  Link as LinkIcon,
  Lock,
  Pencil,
  Pin,
  PinOff,
  Smile,
  Star,
  Trash2,
  UserPlus,
} from '@lucide/vue'
import type { MenuEntry } from '@/lib/itemMenu'
import type { ViewTab } from '@/lib/listViews'

const PROTECTED = 'Vue protégée : retirez d’abord la protection.'

/**
 * Menu d'une vue enregistrée : renommer, épingler, ouvrir par défaut, icône, ordre, lien, partage,
 * protection.
 */
export function viewMenu(
  tab: ViewTab,
  edges: { canLeft: boolean; canRight: boolean },
  autosave = false,
): MenuEntry[] {
  const exportAction: MenuEntry = {
    kind: 'action',
    id: 'export',
    label: 'Exporter la vue en CSV',
    icon: Download,
  }
  const templateAction: MenuEntry = {
    kind: 'action',
    id: 'save-template',
    label: 'Enregistrer comme modèle',
    icon: FileStack,
  }
  if (tab.builtin) return [exportAction, templateAction]

  const locked = tab.protected ? PROTECTED : undefined
  const action = (
    id: string,
    label: string,
    icon: Component,
    reason?: string,
    danger?: boolean,
  ): MenuEntry => ({
    kind: 'action',
    id,
    label,
    icon,
    ...(danger ? { danger: true } : {}),
    ...(reason ? { disabled: true, reason } : {}),
  })
  return [
    exportAction,
    { kind: 'separator', id: 'export-separator' },
    action('rename', 'Renommer', Pencil, locked),
    action('pin', tab.pinned ? 'Désépingler' : 'Épingler', tab.pinned ? PinOff : Pin),
    action(
      'default',
      tab.isDefault ? 'Ne plus ouvrir par défaut' : 'Ouvrir par défaut',
      Star,
      locked,
    ),
    action('icon', 'Changer l’icône', Smile, locked),
    action('duplicate', 'Dupliquer', Copy),
    templateAction,
    action(
      'move-left',
      'Déplacer à gauche',
      ArrowLeft,
      locked ?? (edges.canLeft ? undefined : 'Déjà en première position.'),
    ),
    action(
      'move-right',
      'Déplacer à droite',
      ArrowRight,
      locked ?? (edges.canRight ? undefined : 'Déjà en dernière position.'),
    ),
    action(
      'autosave',
      autosave ? 'Désactiver l’enregistrement automatique' : 'Activer l’enregistrement automatique',
      CloudCheck,
      locked,
    ),
    action('copy-link', 'Copier le lien', LinkIcon),
    action('share', 'Partager avec un utilisateur…', UserPlus),
    action('protect', tab.protected ? 'Retirer la protection' : 'Protéger la vue', Lock),
    { kind: 'separator', id: 's1' },
    action(
      'remove',
      'Supprimer',
      Trash2,
      locked ?? (tab.standard ? 'Une vue standard ne peut pas être archivée.' : undefined),
      true,
    ),
  ]
}
