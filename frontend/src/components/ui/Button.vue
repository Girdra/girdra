<script setup lang="ts">
import { Button as BaseButton } from '@/components/ui/button'
import { cn } from '@/lib/utils'

const props = withDefaults(
  defineProps<{
    variant?: 'default' | 'outline' | 'ghost' | 'danger'
    size?: 'default' | 'sm' | 'icon'
    class?: string
    type?: 'button' | 'submit'
  }>(),
  { variant: 'default', size: 'default', type: 'button' },
)
const variants = {
  default: 'default',
  outline: 'outline',
  ghost: 'ghost',
  danger: 'destructive',
} as const
const sizes = { default: 'h-10 px-4', sm: 'h-8 px-3 text-xs', icon: 'size-10 p-0' } as const
</script>
<template>
  <BaseButton
    :type="type"
    :variant="variants[variant]"
    :class="cn('gap-2 rounded-lg', sizes[size], props.class)"
  >
    <slot />
  </BaseButton>
</template>
