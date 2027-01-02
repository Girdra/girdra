<script setup lang="ts">
import { computed } from 'vue'
import {
  CalendarDays,
  CheckSquare,
  CircleDollarSign,
  GitPullRequest,
  Hash,
  Link2,
  ListFilter,
  ListPlus,
  Tag,
  Text,
} from '@/components/icons'

const props = defineProps<{ type: string }>()
const icons = {
  text: Text,
  number: Hash,
  amount: CircleDollarSign,
  date: CalendarDays,
  checkbox: CheckSquare,
  select: ListFilter,
  'multi-select': ListPlus,
  tags: Tag,
  relation: Link2,
  'pull-request': GitPullRequest,
}
const icon = computed(() => icons[props.type as keyof typeof icons] ?? Text)
</script>

<template>
  <component :is="icon" class="size-3.5 shrink-0" aria-hidden="true" />
</template>
