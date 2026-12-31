<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import Button from '@/components/ui/Button.vue'
import Modal from '@/components/ui/Modal.vue'
import type { OrganizationList } from '@/lib/api'
import type { MoveDestination } from '@/lib/workspace'
import { t } from '@/i18n'

const props = defineProps<{
  open: boolean
  list: OrganizationList | null
  destinations: MoveDestination[]
  busy?: boolean
}>()
const emit = defineEmits<{ close: []; move: [destination: MoveDestination] }>()

const selected = ref('')
const isCurrent = (destination: MoveDestination) =>
  destination.spaceId === (props.list?.spaceId ?? '') &&
  destination.folderId === (props.list?.folderId ?? '')
const chosen = computed(() => props.destinations.find((entry) => entry.key === selected.value))

watch(
  () => props.open,
  (open) => {
    if (open) selected.value = props.destinations.find(isCurrent)?.key ?? ''
  },
  { immediate: true },
)

function submit() {
  if (chosen.value && !isCurrent(chosen.value)) emit('move', chosen.value)
}
</script>

<template>
  <Modal
    :open="open"
    :title="t('common.moveNamed', { name: list?.name ?? t('hierarchy.theList') })"
    :description="t('hierarchy.move.hint')"
    @close="emit('close')"
  >
    <form class="space-y-4" @submit.prevent="submit">
      <div role="radiogroup" :aria-label="t('hierarchy.move.destination')" class="grid gap-1.5">
        <label
          v-for="destination in destinations"
          :key="destination.key"
          class="flex cursor-pointer items-center gap-2 rounded-md border px-3 py-2 text-sm has-[:checked]:border-primary has-[:checked]:bg-accent has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-ring"
        >
          <input
            v-model="selected"
            type="radio"
            name="move-destination"
            :value="destination.key"
            class="sr-only"
          />
          <span class="min-w-0 flex-1 truncate">{{ destination.label }}</span>
          <span v-if="isCurrent(destination)" class="text-xs text-muted-foreground">{{
            t('hierarchy.move.current')
          }}</span>
        </label>
        <p v-if="!destinations.length" class="text-sm text-muted-foreground">
          {{ t('hierarchy.move.empty') }}
        </p>
      </div>
      <div class="flex justify-end gap-2">
        <Button variant="outline" @click="emit('close')">{{ t('common.cancel') }}</Button>
        <Button type="submit" :disabled="busy || !chosen || isCurrent(chosen)">
          {{ busy ? t('common.moving') : t('common.move') }}
        </Button>
      </div>
    </form>
  </Modal>
</template>
