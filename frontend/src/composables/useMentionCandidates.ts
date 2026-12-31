import { computed, ref, watch, type Ref } from 'vue'
import { api, type AssigneeCandidate } from '@/lib/api'
import { assignableMembers } from '@/lib/assignees'
import type { MentionCandidate } from '@/lib/mentions'
import { useHouseholdMembers } from '@/composables/useHouseholdMembers'

/**
 * Personnes qu'on peut mentionner dans un commentaire : les utilisateurs qui voient
 * l'élément (le propriétaire et les administrateurs voient tout). Les autres ne liraient
 * pas le commentaire ; l'API refuserait la mention.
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
