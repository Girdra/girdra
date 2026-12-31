import { t } from '@/i18n'

/**
 * Central registry of the keyboard shortcuts: a single source to listen to them, show them in the
 * help (`?`) and display them in the menus. No action is reserved for the keyboard: each shortcut
 * doubles a command that can already be reached with the mouse.
 */
export type ShortcutId =
  | 'palette'
  | 'help'
  | 'close'
  | 'new-item'
  | 'new-item-anywhere'
  | 'go-inbox'
  | 'go-home'
  | 'item.next'
  | 'item.previous'
  | 'item.open'
  | 'item.rename'
  | 'item.duplicate'
  | 'item.copy-link'
  | 'item.archive'

export type Chord = {
  /** Value of `KeyboardEvent.key`, compared without regard to case. */
  key: string
  /** Command (⌘) or Control. */
  mod?: boolean
  shift?: boolean
  alt?: boolean
}

export type ShortcutGroup = 'general' | 'navigation' | 'creation' | 'items'

export type Shortcut = {
  id: ShortcutId
  label: string
  group: ShortcutGroup
  /** A chord, or a sequence (“G” then “I”). */
  chords: Chord[]
  /** Stays active in an input field: reserved for combinations with ⌘ / Ctrl. */
  typing?: boolean
}

export const SHORTCUTS: Shortcut[] = [
  {
    id: 'palette',
    label: t('shortcuts.openPalette'),
    group: 'general',
    chords: [{ key: 'k', mod: true }],
    typing: true,
  },
  {
    id: 'help',
    label: t('shortcuts.showHelp'),
    group: 'general',
    chords: [{ key: '?' }],
  },
  {
    id: 'close',
    label: t('shortcuts.closeWindow'),
    group: 'general',
    chords: [{ key: 'Escape' }],
  },
  {
    id: 'new-item',
    label: t('nav.newItem.title'),
    group: 'creation',
    chords: [{ key: 'n' }],
  },
  {
    id: 'new-item-anywhere',
    label: t('shortcuts.newItem'),
    group: 'creation',
    chords: [{ key: 'n', mod: true, shift: true }],
    typing: true,
  },
  {
    id: 'go-inbox',
    label: t('shortcuts.goInbox'),
    group: 'navigation',
    chords: [{ key: 'g' }, { key: 'i' }],
  },
  {
    id: 'go-home',
    label: t('shortcuts.goHome'),
    group: 'navigation',
    chords: [{ key: 'g' }, { key: 'h' }],
  },
  {
    id: 'item.next',
    label: t('panel.next'),
    group: 'items',
    chords: [{ key: 'ArrowDown' }],
  },
  {
    id: 'item.previous',
    label: t('panel.previous'),
    group: 'items',
    chords: [{ key: 'ArrowUp' }],
  },
  {
    id: 'item.open',
    label: t('inbox.pane.open'),
    group: 'items',
    chords: [{ key: 'Enter' }],
  },
  {
    id: 'item.rename',
    label: t('common.rename'),
    group: 'items',
    chords: [{ key: 'F2' }],
  },
  {
    id: 'item.duplicate',
    label: t('common.duplicate'),
    group: 'items',
    chords: [{ key: 'd', mod: true }],
  },
  {
    id: 'item.copy-link',
    label: t('topbar.copyLink'),
    group: 'items',
    chords: [{ key: 'l', mod: true }],
  },
  {
    id: 'item.archive',
    label: t('common.archive'),
    group: 'items',
    chords: [{ key: 'Backspace' }],
  },
]

export const shortcutById = (id: ShortcutId): Shortcut => SHORTCUTS.find((s) => s.id === id)!

/** How long the second key of a sequence is awaited. */
export const SEQUENCE_TIMEOUT_MS = 1200

export function isMac(platform: string = globalThis.navigator?.platform ?? ''): boolean {
  return /mac|iphone|ipad/i.test(platform)
}

const isLetterOrDigit = (key: string) => /^[a-z0-9]$/i.test(key)

/** Does the event match this chord? Symbols (“?”) ignore the state of Shift. */
export function matchesChord(event: KeyboardEvent, chord: Chord): boolean {
  if (event.key.toLowerCase() !== chord.key.toLowerCase()) return false
  if (Boolean(chord.mod) !== (event.ctrlKey || event.metaKey)) return false
  if (Boolean(chord.alt) !== event.altKey) return false
  if (chord.key.length > 1 || isLetterOrDigit(chord.key))
    return Boolean(chord.shift) === event.shiftKey
  return true
}

const KEY_LABEL: Record<string, string> = {
  Backspace: '⌫',
  Enter: '↵',
  Escape: t('shortcuts.key.escape'),
  ArrowUp: '↑',
  ArrowDown: '↓',
  ArrowLeft: '←',
  ArrowRight: '→',
}

export function formatChord(chord: Chord, mac: boolean = isMac()): string {
  const key = KEY_LABEL[chord.key] ?? (chord.key.length === 1 ? chord.key.toUpperCase() : chord.key)
  const parts = [
    chord.mod ? (mac ? '⌘' : 'Ctrl') : '',
    chord.alt ? (mac ? '⌥' : 'Alt') : '',
    chord.shift ? (mac ? '⇧' : t('shortcuts.key.shift')) : '',
    key,
  ].filter(Boolean)
  return mac ? parts.join('') : parts.join('+')
}

/** Text shown for a shortcut: “⌘K”, “Ctrl+K”, “G then I”. */
export function shortcutText(id: ShortcutId, mac: boolean = isMac()): string {
  return shortcutById(id)
    .chords.map((chord) => formatChord(chord, mac))
    .reduce((first, second) => t('shortcuts.sequence', { first, second }))
}

/** True when the typed keys go to a text field: simple shortcuts hold back. */
export function isTypingTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false
  if (target.isContentEditable) return true
  if (['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName)) return true
  const role = target.getAttribute('role')
  return role === 'textbox' || role === 'combobox' || role === 'searchbox'
}

/**
 * Keys that buttons, links and options handle themselves: a simple shortcut does not take them
 * over.
 */
const WIDGET_KEYS = new Set([
  'enter',
  ' ',
  'backspace',
  'arrowup',
  'arrowdown',
  'arrowleft',
  'arrowright',
])

export const ownsKey = (chord: Chord) => WIDGET_KEYS.has(chord.key.toLowerCase())

export function isInteractiveTarget(target: EventTarget | null): boolean {
  return (
    target instanceof HTMLElement &&
    Boolean(
      target.closest(
        'button, a[href], summary, [role="button"], [role="menuitem"], [role="option"], [role="tab"], [role="treeitem"], [role="checkbox"], [role="radio"]',
      ),
    )
  )
}

/** A modal dialog is open: simple shortcuts leave the keyboard to it. */
export function hasOpenDialog(root: ParentNode = document): boolean {
  return Boolean(
    root.querySelector(
      '[role="dialog"][data-state="open"], [role="alertdialog"][data-state="open"]',
    ),
  )
}

/** Shortcuts whose combination requires neither ⌘/Ctrl nor Alt: sensitive to text input. */
export const isPlain = (shortcut: Shortcut) =>
  !shortcut.chords.some((chord) => chord.mod || chord.alt)

/**
 * Follows two-key sequences (“G” then “I”): returns the id to trigger when the event completes a
 * sequence, `pending` when it starts one, otherwise `null`.
 */
export function createSequenceTracker(
  now: () => number = () => Date.now(),
  timeout: number = SEQUENCE_TIMEOUT_MS,
) {
  let first: { key: string; at: number } | null = null
  return {
    feed(event: KeyboardEvent, candidates: Shortcut[]): ShortcutId | 'pending' | null {
      const sequences = candidates.filter((shortcut) => shortcut.chords.length === 2)
      if (first && now() - first.at <= timeout) {
        const opened = first.key
        first = null
        const done = sequences.find(
          (shortcut) =>
            shortcut.chords[0]!.key.toLowerCase() === opened &&
            matchesChord(event, shortcut.chords[1]!),
        )
        if (done) return done.id
      }
      first = null
      const start = sequences.find((shortcut) => matchesChord(event, shortcut.chords[0]!))
      if (start) {
        first = { key: start.chords[0]!.key.toLowerCase(), at: now() }
        return 'pending'
      }
      return null
    },
    reset() {
      first = null
    },
  }
}
