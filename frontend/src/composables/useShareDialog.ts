import { readonly, ref } from 'vue'
import type { ShareTarget } from '@/lib/access'

const target = ref<ShareTarget | null>(null)

/** “Share…” dialog, unique in the application and opened from the menus. */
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
