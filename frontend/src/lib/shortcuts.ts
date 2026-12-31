/**
 * Registre central des raccourcis clavier : une seule source pour les écouter, les afficher
 * dans l'aide (`?`) et les indiquer dans les menus. Aucune action n'est réservée au clavier :
 * chaque raccourci double une commande déjà accessible à la souris.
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
  /** Valeur de `KeyboardEvent.key`, comparée sans tenir compte de la casse. */
  key: string
  /** Commande (⌘) ou Contrôle. */
  mod?: boolean
  shift?: boolean
  alt?: boolean
}

export type ShortcutGroup = 'Général' | 'Navigation' | 'Création' | 'Éléments'

export type Shortcut = {
  id: ShortcutId
  label: string
  group: ShortcutGroup
  /** Un accord, ou une séquence (« G » puis « I »). */
  chords: Chord[]
  /** Reste actif dans un champ de saisie : réservé aux combinaisons avec ⌘ / Ctrl. */
  typing?: boolean
}

export const SHORTCUTS: Shortcut[] = [
  {
    id: 'palette',
    label: 'Ouvrir la palette de commandes',
    group: 'Général',
    chords: [{ key: 'k', mod: true }],
    typing: true,
  },
  { id: 'help', label: 'Afficher les raccourcis', group: 'Général', chords: [{ key: '?' }] },
  { id: 'close', label: 'Fermer une fenêtre', group: 'Général', chords: [{ key: 'Escape' }] },
  { id: 'new-item', label: 'Nouvel élément', group: 'Création', chords: [{ key: 'n' }] },
  {
    id: 'new-item-anywhere',
    label: 'Nouvel élément, même depuis un champ',
    group: 'Création',
    chords: [{ key: 'n', mod: true, shift: true }],
    typing: true,
  },
  {
    id: 'go-inbox',
    label: 'Aller à l’Inbox',
    group: 'Navigation',
    chords: [{ key: 'g' }, { key: 'i' }],
  },
  {
    id: 'go-home',
    label: 'Aller à l’accueil',
    group: 'Navigation',
    chords: [{ key: 'g' }, { key: 'h' }],
  },
  { id: 'item.next', label: 'Élément suivant', group: 'Éléments', chords: [{ key: 'ArrowDown' }] },
  {
    id: 'item.previous',
    label: 'Élément précédent',
    group: 'Éléments',
    chords: [{ key: 'ArrowUp' }],
  },
  { id: 'item.open', label: 'Ouvrir l’élément', group: 'Éléments', chords: [{ key: 'Enter' }] },
  { id: 'item.rename', label: 'Renommer', group: 'Éléments', chords: [{ key: 'F2' }] },
  {
    id: 'item.duplicate',
    label: 'Dupliquer',
    group: 'Éléments',
    chords: [{ key: 'd', mod: true }],
  },
  {
    id: 'item.copy-link',
    label: 'Copier le lien',
    group: 'Éléments',
    chords: [{ key: 'l', mod: true }],
  },
  { id: 'item.archive', label: 'Archiver', group: 'Éléments', chords: [{ key: 'Backspace' }] },
]

export const shortcutById = (id: ShortcutId): Shortcut => SHORTCUTS.find((s) => s.id === id)!

/** Durée pendant laquelle la seconde touche d'une séquence est attendue. */
export const SEQUENCE_TIMEOUT_MS = 1200

export function isMac(platform: string = globalThis.navigator?.platform ?? ''): boolean {
  return /mac|iphone|ipad/i.test(platform)
}

const isLetterOrDigit = (key: string) => /^[a-z0-9]$/i.test(key)

/** L'événement correspond-il à cet accord ? Les symboles (« ? ») ignorent l'état de Maj. */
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
  Escape: 'Échap',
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
    chord.shift ? (mac ? '⇧' : 'Maj') : '',
    key,
  ].filter(Boolean)
  return mac ? parts.join('') : parts.join('+')
}

/** Texte affiché pour un raccourci : « ⌘K », « Ctrl+K », « G puis I ». */
export function shortcutText(id: ShortcutId, mac: boolean = isMac()): string {
  return shortcutById(id)
    .chords.map((chord) => formatChord(chord, mac))
    .join(' puis ')
}

/** Vrai quand les touches saisies vont dans un champ de texte : les raccourcis simples s'abstiennent. */
export function isTypingTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false
  if (target.isContentEditable) return true
  if (['INPUT', 'TEXTAREA', 'SELECT'].includes(target.tagName)) return true
  const role = target.getAttribute('role')
  return role === 'textbox' || role === 'combobox' || role === 'searchbox'
}

/** Touches que les boutons, liens et options gèrent eux-mêmes : un raccourci simple ne les détourne pas. */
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

/** Une fenêtre modale est ouverte : les raccourcis simples lui laissent le clavier. */
export function hasOpenDialog(root: ParentNode = document): boolean {
  return Boolean(
    root.querySelector(
      '[role="dialog"][data-state="open"], [role="alertdialog"][data-state="open"]',
    ),
  )
}

/** Raccourcis dont la combinaison ne demande ni ⌘/Ctrl ni Alt : sensibles à la saisie de texte. */
export const isPlain = (shortcut: Shortcut) =>
  !shortcut.chords.some((chord) => chord.mod || chord.alt)

/**
 * Suit les séquences à deux touches (« G » puis « I ») : renvoie l'identifiant à déclencher quand
 * l'événement complète une séquence, `pending` quand il en ouvre une, sinon `null`.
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
