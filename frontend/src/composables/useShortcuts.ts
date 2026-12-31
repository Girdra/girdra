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
 * Listens to the keyboard for the shortcuts of the registry whose action is given by `handlers`.
 * Simple shortcuts (without ⌘/Ctrl/Alt) are silent while typing and when a modal dialog is open; an
 * event already handled (`defaultPrevented`) is left as it is.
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

    // Sequences are simple keys: they do not start while typing or below a dialog.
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
      // Enter, arrows and Backspace belong to the focused button, link or option.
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
