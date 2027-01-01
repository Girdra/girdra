<script setup lang="ts">
import type { PrimitiveProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { Primitive } from 'reka-ui'
import { cn } from '@/lib/utils'

// `as` added to the shadcn-vue component: Girdra relies on `section` cards (role, label).
const props = withDefaults(defineProps<PrimitiveProps & { class?: HTMLAttributes['class'] }>(), {
  as: 'div',
})
</script>

<template>
  <Primitive
    data-slot="card"
    :as="props.as"
    :class="
      cn('bg-card text-card-foreground flex flex-col gap-6 rounded-lg border py-6', props.class)
    "
  >
    <slot />
  </Primitive>
</template>
