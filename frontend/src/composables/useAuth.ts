import { computed, readonly, ref } from 'vue'
import { api, ApiError } from '@/lib/api'
import type { User } from '@/types/api'
import { bindOfflineOwner } from '@/pwa/offlineStore'
import { assigneeIdOf } from '@/lib/assignees'

const user = ref<User | null>(null)
const loading = ref(true)

export function useAuth() {
  async function load() {
    loading.value = true

    try {
      await api.refresh()
      const session = await api.session()
      user.value =
        session.authenticated && session.email
          ? {
              email: session.email,
              name: session.name || session.email.split('@')[0] || session.email,
              ...(session.picture ? { picture: session.picture } : {}),
              role: session.role ?? 'owner',
              ...(session.memberId ? { memberId: session.memberId } : {}),
            }
          : null
      // Le cache hors ligne chiffré appartient au propriétaire : un membre n'en a pas.
      await bindOfflineOwner(user.value && isAdminRole(user.value.role) ? user.value.email : null)
    } catch (error) {
      // Un 401 est l'état normal d'un visiteur sans session : seules les vraies pannes sont journalisées.
      if (!(error instanceof ApiError && error.status === 401)) console.error(error)
      user.value = null
      await bindOfflineOwner(null)
    } finally {
      loading.value = false
    }
  }

  async function logout() {
    await api.logout()
    user.value = null
  }

  return {
    user: readonly(user),
    /** Propriétaire ou administrateur : gère les utilisateurs et leurs accès. */
    isAdmin: computed(() => isAdminRole(user.value?.role)),
    /** Identifiant d'assignation de la personne connectée (« Assigné à moi »). */
    assigneeId: computed(() => assigneeIdOf(user.value)),
    loading: readonly(loading),
    load,
    logout,
    loginUrl: '/api/auth/login',
  }
}

/** Un rôle absent (session antérieure aux rôles) est celui du propriétaire. */
export function isAdminRole(role: User['role']): boolean {
  return role === undefined || role === 'owner' || role === 'admin'
}
