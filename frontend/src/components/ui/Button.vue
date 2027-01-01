<script setup lang="ts">
import { Button as BaseButton } from '@/components/ui/button'
import { cn } from '@/lib/utils'

const props = withDefaults(
  defineProps<{
    variant?: 'default' | 'outline' | 'ghost' | 'danger' | 'secondary'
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
  secondary: 'secondary',
  danger: 'destructive',
} as const
const sizes = { default: 'h-9 px-3.5', sm: 'h-7 px-2.5 text-xs', icon: 'size-9 p-0' } as const
</script>
<template>
  <BaseButton
    :type="type"
    :variant="variants[variant]"
    :class="cn('gap-2 rounded-md', sizes[size], props.class)"
  >
    <slot />
  </BaseButton>
</template>
