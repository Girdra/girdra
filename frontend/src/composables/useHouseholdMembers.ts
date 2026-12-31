import { computed, readonly, ref } from 'vue'
import { api } from '@/lib/api'
import { setMentionDirectory } from '@/lib/mentions'
import type { Person } from '@/lib/people'
import type { HouseholdInviteInput, HouseholdMember } from '@/types/api'
import { t } from '@/i18n'

const members = ref<HouseholdMember[]>([])
const loaded = ref(false)
const loading = ref(false)
const error = ref('')
let pending: Promise<void> | null = null

// The mentions of comments show the current name and picture of the members.
setMentionDirectory(() =>
  members.value.map((member) => ({
    id: member.id,
    name: member.name,
    ...(member.picture ? { picture: member.picture } : {}),
  })),
)

/** Members shared by the application (avatars, Settings › Members). */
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
        error.value = reason instanceof Error ? reason.message : t('members.unavailable')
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

  /** Active people (owner first), for the avatars. */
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

/** Resets the shared state between two tests. */
export function resetHouseholdMembersForTests() {
  members.value = []
  loaded.value = false
  loading.value = false
  error.value = ''
  pending = null
}
