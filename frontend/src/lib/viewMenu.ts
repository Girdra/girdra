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
} from '@/components/icons'
import type { MenuEntry } from '@/lib/itemMenu'
import type { ViewTab } from '@/lib/listViews'
import { t } from '@/i18n'

const PROTECTED = t('view.removeProtectionFirst')

/** Menu of a saved view: rename, pin, open by default, icon, order, link, sharing, protection. */
export function viewMenu(
  tab: ViewTab,
  edges: { canLeft: boolean; canRight: boolean },
  autosave = false,
): MenuEntry[] {
  const exportAction: MenuEntry = {
    kind: 'action',
    id: 'export',
    label: t('view.exportCsv'),
    icon: Download,
  }
  const templateAction: MenuEntry = {
    kind: 'action',
    id: 'save-template',
    label: t('itemMenu.saveAsTemplate'),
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
    action('rename', t('common.rename'), Pencil, locked),
    action('pin', tab.pinned ? t('common.unpin') : t('common.pin'), tab.pinned ? PinOff : Pin),
    action('default', tab.isDefault ? t('view.unsetDefault') : t('view.setDefault'), Star, locked),
    action('icon', t('view.changeIcon'), Smile, locked),
    action('duplicate', t('common.duplicate'), Copy),
    templateAction,
    action(
      'move-left',
      t('view.moveLeft'),
      ArrowLeft,
      locked ?? (edges.canLeft ? undefined : t('itemMenu.firstPosition')),
    ),
    action(
      'move-right',
      t('view.moveRight'),
      ArrowRight,
      locked ?? (edges.canRight ? undefined : t('itemMenu.lastPosition')),
    ),
    action('autosave', autosave ? t('view.autosaveOff') : t('view.autosaveOn'), CloudCheck, locked),
    action('copy-link', t('topbar.copyLink'), LinkIcon),
    action('share', t('topbar.shareWithMember'), UserPlus),
    action('protect', tab.protected ? t('view.unprotect') : t('view.protect'), Lock),
    { kind: 'separator', id: 's1' },
    action(
      'remove',
      t('common.delete'),
      Trash2,
      locked ?? (tab.standard ? t('view.standardNotArchivable') : undefined),
      true,
    ),
  ]
}
