import { toast } from 'vue-sonner'
import { t } from '@/i18n'

type SaveMessages = { loading?: string; success?: string; error?: string }

/**
 * Short-lived save notifications: “running”, “done”, “failed”. A failure stays longer to leave time
 * to read it.
 */
export function useToast() {
  /** Follows a save promise and returns its result (or `undefined` on failure). */
  async function trackSave<T>(
    work: Promise<T>,
    messages: SaveMessages = {},
  ): Promise<T | undefined> {
    const id = toast.loading(messages.loading ?? t('common.saving'))
    try {
      const result = await work
      toast.success(messages.success ?? t('common.saved'), { id })
      return result
    } catch {
      toast.error(messages.error ?? t('common.saveFailed'), { id, duration: 8000 })
      return undefined
    }
  }

  return {
    trackSave,
    success: (message: string) => toast.success(message),
    error: (message: string) => toast.error(message, { duration: 8000 }),
    info: (message: string) => toast.info(message),
    /** Message with an “Undo” button: the action stays possible for a few seconds. */
    undoable: (message: string, undo: () => void) =>
      toast(message, { action: { label: t('common.cancel'), onClick: undo }, duration: 8000 }),
  }
}
