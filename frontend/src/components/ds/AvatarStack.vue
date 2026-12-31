<script setup lang="ts">
import { computed } from 'vue'
import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar'
import { initials, type Person } from '@/lib/people'

const props = withDefaults(defineProps<{ people: Person[]; max?: number }>(), { max: 3 })

const shown = computed(() => props.people.slice(0, props.max))
const hidden = computed(() => Math.max(0, props.people.length - props.max))
const names = computed(() => props.people.map((person) => person.name).join(', '))
</script>

<template>
  <span
    v-if="people.length"
    role="img"
    :aria-label="names"
    :title="names"
    class="inline-flex shrink-0 items-center -space-x-1.5"
  >
    <Avatar
      v-for="person in shown"
      :key="person.name"
      aria-hidden="true"
      class="size-6 border-2 border-surface"
    >
      <AvatarImage v-if="person.src" :src="person.src" alt="" />
      <AvatarFallback class="ds-caption bg-tag-brand text-tag-brand-fg">{{
        initials(person.name)
      }}</AvatarFallback>
    </Avatar>
    <span
      v-if="hidden"
      aria-hidden="true"
      class="ds-caption grid size-6 place-items-center rounded-full border-2 border-surface bg-subtle text-fg-secondary"
      >+{{ hidden }}</span
    >
  </span>
</template>
