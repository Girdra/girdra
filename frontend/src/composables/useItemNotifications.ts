import { ref, watch } from 'vue'
import { api } from '@/lib/api'
import type { GirdraNotification } from '@/types/api'

/** Inbox notifications about an item; empty as long as no item is open. */
export function useItemNotifications(itemId: () => string | undefined) {
  const notifications = ref<GirdraNotification[]>([])
  watch(
    itemId,
    async (id) => {
      notifications.value = []
      if (!id) return
      try {
        const all = await api.notifications()
        // the list may have changed during the request
        if (itemId() === id)
          notifications.value = (Array.isArray(all) ? all : []).filter(
            (notification) => notification.itemId === id,
          )
      } catch {
        notifications.value = []
      }
    },
    { immediate: true },
  )
  return { notifications }
}
