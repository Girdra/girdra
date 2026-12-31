<script setup lang="ts">
import { computed, onMounted } from 'vue'
import AvatarStack from '@/components/ds/AvatarStack.vue'
import { assigneePeople } from '@/lib/assignees'
import { useHouseholdMembers } from '@/composables/useHouseholdMembers'

/** Ronds d'avatar des personnes assignées à un élément, dans les lignes, cartes et colonnes. */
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
