import { readonly, ref } from 'vue'
import type { ShareTarget } from '@/lib/access'

const target = ref<ShareTarget | null>(null)

/** Fenêtre « Partager… », unique dans l'application et ouverte depuis les menus. */
export function useShareDialog() {
  return {
    target: readonly(target),
    open: (value: ShareTarget) => {
      target.value = value
    },
    close: () => {
      target.value = null
    },
  }
}
