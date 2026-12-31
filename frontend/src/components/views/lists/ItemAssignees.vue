<script setup lang="ts">
import { computed, onMounted } from 'vue'
import AvatarStack from '@/components/ds/AvatarStack.vue'
import { assigneePeople } from '@/lib/assignees'
import { useHouseholdMembers } from '@/composables/useHouseholdMembers'

/** Avatars of the people assigned to an item, in rows, cards and columns. */
const props = defineProps<{ assignees?: string[] | undefined }>()

const household = useHouseholdMembers()
const people = computed(() => assigneePeople(props.assignees, household.members.value))

onMounted(() => {
  if (props.assignees?.length) void household.load()
})
</script>

<template>
  <AvatarStack v-if="people.length" :people="people" data-testid="item-assignees" />
</template>
