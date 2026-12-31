import { ref } from 'vue'
import { api } from '@/lib/api'

const count = ref(0)

/** Number of unread notifications, shown in the sidebar (outside the Inbox tab). */
export function useInboxBadge() {
  async function refresh() {
    try {
      const items = await api.notifications()
      count.value = Array.isArray(items) ? items.filter((item) => !item.readAt).length : 0
    } catch {
      // the counter keeps its last value: the Inbox reports its own errors
    }
  }
  return { count, refresh }
}
