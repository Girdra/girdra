import { toast } from 'vue-sonner'

type SaveMessages = { loading?: string; success?: string; error?: string }

/**
 * Notifications éphémères d'enregistrement : « en cours », « réussi », « échec ».
 * L'échec reste affiché plus longtemps pour laisser le temps de le lire.
 */
export function useToast() {
  /** Suit une promesse d'enregistrement et renvoie son résultat (ou `undefined` en cas d'échec). */
  async function trackSave<T>(
    work: Promise<T>,
    messages: SaveMessages = {},
  ): Promise<T | undefined> {
    const id = toast.loading(messages.loading ?? 'Enregistrement…')
    try {
      const result = await work
      toast.success(messages.success ?? 'Enregistré', { id })
      return result
    } catch {
      toast.error(messages.error ?? 'Échec de l’enregistrement', { id, duration: 8000 })
      return undefined
    }
  }

  return {
    trackSave,
    success: (message: string) => toast.success(message),
    error: (message: string) => toast.error(message, { duration: 8000 }),
    info: (message: string) => toast.info(message),
    /** Message avec un bouton « Annuler » : l'action reste possible pendant quelques secondes. */
    undoable: (message: string, undo: () => void) =>
      toast(message, { action: { label: 'Annuler', onClick: undo }, duration: 8000 }),
  }
}
