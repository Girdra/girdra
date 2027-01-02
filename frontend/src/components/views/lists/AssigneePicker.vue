<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Check, UserPlus } from '@/components/icons'
import Popover from '@/components/ui/Popover.vue'
import AvatarStack from '@/components/ds/AvatarStack.vue'
import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar'
import { api, type AssigneeCandidate } from '@/lib/api'
import { assignableMembers, assigneePeople, toggleAssignee } from '@/lib/assignees'
import { initials } from '@/lib/people'
import { useAuth } from '@/composables/useAuth'
import { useHouseholdMembers } from '@/composables/useHouseholdMembers'
import type { HouseholdMember } from '@/types/api'
import { t } from '@/i18n'

/**
 * “Assigned to”: members who can see the item are chosen directly. A member who cannot see it yet
 * is offered separately; an administrator can share the item with them and assign it in one step.
 */
const props = defineProps<{ itemId: string; itemTitle: string; disabled?: boolean }>()
const assignees = defineModel<string[]>({ default: () => [] })

const { isAdmin } = useAuth()
const household = useHouseholdMembers()
const open = ref(false)
const candidates = ref<AssigneeCandidate[] | null>(null)
const busy = ref('')
const error = ref('')

const members = computed(() => assignableMembers(household.members.value))
const people = computed(() => assigneePeople(assignees.value, household.members.value))
const hasAccess = (member: HouseholdMember) =>
  member.role === 'owner' ||
  member.role === 'admin' ||
  Boolean(candidates.value?.find((candidate) => candidate.memberId === member.id)?.access)
const withAccess = computed(() =>
  members.value.filter((member) => assignees.value.includes(member.id) || hasAccess(member)),
)
const withoutAccess = computed(() =>
  candidates.value
    ? members.value.filter((member) => !assignees.value.includes(member.id) && !hasAccess(member))
    : [],
)
const summary = computed(() =>
  people.value.length ? people.value.map((person) => person.name).join(', ') : t('assignee.nobody'),
)

watch(open, async (value) => {
  if (!value) return
  error.value = ''
  void household.load()
  try {
    candidates.value = await api.assigneeCandidates(props.itemId)
  } catch {
    candidates.value = []
    error.value = t('assignee.loadFailed')
  }
})

function toggle(member: HouseholdMember) {
  assignees.value = toggleAssignee(assignees.value, member.id)
}

/** Shares the item (as read only for a read-only member), then assigns it. */
async function shareAndAssign(member: HouseholdMember) {
  busy.value = member.id
  error.value = ''
  try {
    await api.shareAccess({
      memberId: member.id,
      level: 'item',
      resourceId: props.itemId,
      permission: member.role === 'reader' ? 'read' : 'edit',
    })
    candidates.value = [
      ...(candidates.value ?? []).filter((candidate) => candidate.memberId !== member.id),
      { memberId: member.id, access: true },
    ]
    assignees.value = toggleAssignee(assignees.value, member.id)
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : t('assignee.shareFailed')
  } finally {
    busy.value = ''
  }
}
</script>

<template>
  <div v-if="disabled" class="flex min-h-8 min-w-0 items-center gap-2 px-1">
    <AvatarStack v-if="people.length" :people="people" />
    <span class="ds-body-sm min-w-0 truncate text-fg-secondary">{{ summary }}</span>
  </div>
  <Popover
    v-else
    v-model:open="open"
    :label="t('assignee.assign', { title: itemTitle })"
    :trigger-label="t('assignee.assignedTo', { names: summary })"
    trigger-class="h-auto min-h-8 w-full justify-start border-transparent bg-transparent px-1 font-normal hover:border-line-input"
    panel-class="w-72"
  >
    <template #trigger>
      <AvatarStack v-if="people.length" :people="people" />
      <span class="min-w-0 truncate" :class="people.length ? '' : 'text-fg-tertiary'">{{
        summary
      }}</span>
    </template>
    <div class="grid gap-1" data-testid="assignee-picker">
      <p class="ds-caption px-1 text-fg-tertiary">{{ t('assignee.withAccess') }}</p>
      <button
        v-for="member in withAccess"
        :key="member.id"
        type="button"
        role="menuitemcheckbox"
        :aria-checked="assignees.includes(member.id)"
        class="flex items-center gap-2 rounded-md px-1.5 py-1 text-left hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
        @click="toggle(member)"
      >
        <Avatar aria-hidden="true" class="size-6">
          <AvatarImage v-if="member.picture" :src="member.picture" alt="" />
          <AvatarFallback class="ds-caption bg-tag-brand text-tag-brand-fg">{{
            initials(member.name)
          }}</AvatarFallback>
        </Avatar>
        <span class="min-w-0 flex-1 truncate">{{ member.name }}</span>
        <Check
          v-if="assignees.includes(member.id)"
          class="size-4 shrink-0 text-fg-brand"
          aria-hidden="true"
        />
      </button>
      <template v-if="withoutAccess.length">
        <p class="ds-caption mt-2 px-1 text-fg-tertiary">{{ t('assignee.withoutAccess') }}</p>
        <div
          v-for="member in withoutAccess"
          :key="member.id"
          class="flex items-center gap-2 px-1.5 py-1"
        >
          <span class="min-w-0 flex-1 truncate text-fg-secondary">{{ member.name }}</span>
          <button
            v-if="isAdmin"
            type="button"
            class="ds-caption inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-fg-brand hover:bg-hover disabled:opacity-60"
            :disabled="busy === member.id"
            @click="shareAndAssign(member)"
          >
            <UserPlus class="size-3.5" aria-hidden="true" />{{ t('assignee.shareAndAssign') }}
          </button>
          <span v-else class="ds-caption text-fg-tertiary">{{ t('assignee.askAdmin') }}</span>
        </div>
      </template>
      <p v-if="error" role="alert" class="ds-caption px-1 text-danger">{{ error }}</p>
    </div>
  </Popover>
</template>
