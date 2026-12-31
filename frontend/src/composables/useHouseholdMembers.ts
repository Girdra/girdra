import { computed, readonly, ref } from 'vue'
import { api } from '@/lib/api'
import { setMentionDirectory } from '@/lib/mentions'
import type { Person } from '@/lib/people'
import type { HouseholdInviteInput, HouseholdMember } from '@/types/api'

const members = ref<HouseholdMember[]>([])
const loaded = ref(false)
const loading = ref(false)
const error = ref('')
let pending: Promise<void> | null = null

// Les mentions des commentaires affichent le nom et la photo actuels des membres.
setMentionDirectory(() =>
  members.value.map((member) => ({
    id: member.id,
    name: member.name,
    ...(member.picture ? { picture: member.picture } : {}),
  })),
)

/** Utilisateurs partagés par l'application (avatars, Paramètres › Utilisateurs). */
export function useHouseholdMembers() {
  async function load(force = false) {
    if (pending) return pending
    if (loaded.value && !force) return
    loading.value = true
    error.value = ''
    pending = Promise.resolve()
      .then(() => api.householdMembers())
      .then((values) => {
        members.value = values
        loaded.value = true
      })
      .catch((reason: unknown) => {
        error.value = reason instanceof Error ? reason.message : 'Utilisateurs indisponibles.'
      })
      .finally(() => {
        loading.value = false
        pending = null
      })
    return pending
  }

  function replace(value: HouseholdMember) {
    const index = members.value.findIndex((member) => member.id === value.id)
    members.value =
      index < 0
        ? [...members.value, value]
        : members.value.map((member) => (member.id === value.id ? value : member))
  }

  async function invite(input: HouseholdInviteInput) {
    const result = await api.inviteHouseholdMember(input)
    replace(result.member)
    return result
  }

  async function update(
    member: HouseholdMember,
    role: HouseholdInviteInput['role'],
    apps?: string[],
    applicationRoleOverrides?: Record<string, string>,
  ) {
    const value = await api.updateHouseholdMember(member.id, {
      role,
      ...(apps === undefined ? {} : { apps }),
      ...(applicationRoleOverrides === undefined ? {} : { applicationRoleOverrides }),
      version: member.version,
    })
    replace(value)
    return value
  }

  async function revoke(member: HouseholdMember) {
    const value = await api.revokeHouseholdMember(member.id, member.version)
    replace(value)
    return value
  }

  /** Personnes actives (propriétaire en tête), pour les ronds d'avatar. */
  const people = computed<Person[]>(() =>
    members.value
      .filter((member) => !member.archivedAt && member.status === 'active')
      .map((member) => ({ name: member.name, ...(member.picture ? { src: member.picture } : {}) })),
  )

  return {
    members: readonly(members),
    people,
    loading: readonly(loading),
    error: readonly(error),
    load,
    invite,
    update,
    revoke,
  }
}

/** Remet l'état partagé à zéro entre deux tests. */
export function resetHouseholdMembersForTests() {
  members.value = []
  loaded.value = false
  loading.value = false
  error.value = ''
  pending = null
}
