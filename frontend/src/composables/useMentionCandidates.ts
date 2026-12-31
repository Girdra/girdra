import { computed, ref, watch, type Ref } from 'vue'
import { api, type AssigneeCandidate } from '@/lib/api'
import { assignableMembers } from '@/lib/assignees'
import type { MentionCandidate } from '@/lib/mentions'
import { useHouseholdMembers } from '@/composables/useHouseholdMembers'

/**
 * People who can be mentioned in a comment: the members who can see the item (the owner and the
 * administrators see everything). The others would not read the comment; the API would refuse the
 * mention.
 */
export function useMentionCandidates(itemId: Ref<string | undefined>) {
  const household = useHouseholdMembers()
  const access = ref<AssigneeCandidate[]>([])
  let generation = 0

  watch(
    itemId,
    async (id) => {
      const current = ++generation
      access.value = []
      if (!id) return
      void household.load()
      try {
        const candidates = await api.assigneeCandidates(id)
        if (current === generation) access.value = candidates
      } catch {
        if (current === generation) access.value = []
      }
    },
    { immediate: true },
  )

  return computed<MentionCandidate[]>(() =>
    assignableMembers(household.members.value)
      .filter(
        (member) =>
          member.role === 'owner' ||
          member.role === 'admin' ||
          access.value.some((candidate) => candidate.memberId === member.id && candidate.access),
      )
      .map((member) => ({
        id: member.id,
        name: member.name,
        ...(member.picture ? { picture: member.picture } : {}),
      })),
  )
}
