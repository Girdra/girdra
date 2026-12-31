import { ref, watch } from 'vue'
import { api } from '@/lib/api'
import type { GirdraNotification } from '@/types/api'

/** Notifications de l'Inbox qui portent sur un élément ; vide tant qu'aucun élément n'est ouvert. */
export function useItemNotifications(itemId: () => string | undefined) {
  const notifications = ref<GirdraNotification[]>([])
  watch(
    itemId,
    async (id) => {
      notifications.value = []
      if (!id) return
      try {
        const all = await api.notifications()
        // la liste a pu changer pendant la requête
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
