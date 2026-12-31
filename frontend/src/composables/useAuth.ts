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
      // The encrypted offline cache belongs to the owner: a member does not have one.
      await bindOfflineOwner(user.value && isAdminRole(user.value.role) ? user.value.email : null)
    } catch (error) {
      // A 401 is the normal state of a visitor without a session: only real failures are logged.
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
    /** Owner or administrator: manages the members and their access. */
    isAdmin: computed(() => isAdminRole(user.value?.role)),
    /** Assignment id of the signed-in person (“Assigned to me”). */
    assigneeId: computed(() => assigneeIdOf(user.value)),
    loading: readonly(loading),
    load,
    logout,
    loginUrl: '/api/auth/login',
  }
}

/** A missing role (session older than roles) is that of the owner. */
export function isAdminRole(role: User['role']): boolean {
  return role === undefined || role === 'owner' || role === 'admin'
}
