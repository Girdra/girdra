import { onBeforeUnmount, onMounted } from 'vue'
import {
  SHORTCUTS,
  createSequenceTracker,
  hasOpenDialog,
  isInteractiveTarget,
  isPlain,
  isTypingTarget,
  matchesChord,
  ownsKey,
  type ShortcutId,
} from '@/lib/shortcuts'

export type ShortcutHandlers = Partial<Record<ShortcutId, (event: KeyboardEvent) => void>>

/**
 * Écoute le clavier pour les raccourcis du registre dont `handlers` fournit l'action. Les
 * raccourcis simples (sans ⌘/Ctrl/Alt) se taisent pendant une saisie et quand une fenêtre
 * modale est ouverte ; un événement déjà traité (`defaultPrevented`) est laissé tel quel.
 */
export function useShortcuts(
  handlers: () => ShortcutHandlers,
  enabled: () => boolean = () => true,
) {
  const sequence = createSequenceTracker()

  function onKeydown(event: KeyboardEvent) {
    if (!enabled() || event.defaultPrevented || event.isComposing) return
    const active = handlers()
    const candidates = SHORTCUTS.filter((shortcut) => active[shortcut.id])
    const typing = isTypingTarget(event.target)
    const blocked = typing || hasOpenDialog()

    // Les séquences sont des touches simples : elles ne s'ouvrent ni en saisie ni sous une fenêtre.
    if (!blocked) {
      const found = sequence.feed(event, candidates.filter(isPlain))
      if (found === 'pending') return
      if (found) {
        event.preventDefault()
        active[found]?.(event)
        return
      }
    } else sequence.reset()

    for (const shortcut of candidates) {
      if (shortcut.chords.length !== 1 || !matchesChord(event, shortcut.chords[0]!)) continue
      if (isPlain(shortcut) ? blocked : typing && !shortcut.typing) continue
      // Entrée, flèches et Retour arrière appartiennent au bouton, au lien ou à l'option focalisés.
      if (isPlain(shortcut) && ownsKey(shortcut.chords[0]!) && isInteractiveTarget(event.target))
        continue
      event.preventDefault()
      active[shortcut.id]?.(event)
      return
    }
  }

  onMounted(() => window.addEventListener('keydown', onKeydown))
  onBeforeUnmount(() => window.removeEventListener('keydown', onKeydown))
  return { onKeydown }
}
