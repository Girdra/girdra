import { ref } from 'vue'
import { api } from '@/lib/api'

const count = ref(0)

/** Nombre de notifications non lues, affiché dans la barre latérale (hors onglet de l'Inbox). */
export function useInboxBadge() {
  async function refresh() {
    try {
      const items = await api.notifications()
      count.value = Array.isArray(items) ? items.filter((item) => !item.readAt).length : 0
    } catch {
      // le compteur garde sa dernière valeur : l'Inbox signale elle-même ses erreurs
    }
  }
  return { count, refresh }
}
