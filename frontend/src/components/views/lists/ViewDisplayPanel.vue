<script setup lang="ts">
import { computed } from 'vue'
import { Rows3 } from '@/components/icons'
import { Checkbox } from '@/components/ui/checkbox'
import { RadioGroup, RadioGroupItem } from '@/components/ui/radio-group'
import {
  CHILDREN_MODES,
  toggleVisibleStatus,
  viewControls,
  type ChildrenMode,
  type ViewDensity,
  type ViewKind,
} from '@/lib/listViews'
import { t } from '@/i18n'

/**
 * Display settings of a view, depending on its type: density and sub-items (List), status columns
 * and empty columns (Board), hiding finished items (all).
 */
const props = defineProps<{
  kind: ViewKind
  density: ViewDensity
  children: ChildrenMode
  hideClosed: boolean
  name: string
  /** Statuses of the list, in workflow order (columns of the Board). */
  statuses?: string[]
  visibleStatuses?: string[]
  showEmptyColumns?: boolean
}>()
const emit = defineEmits<{
  'update:density': [density: ViewDensity]
  'update:children': [mode: ChildrenMode]
  'update:hideClosed': [hide: boolean]
  'update:visibleStatuses': [statuses: string[]]
  'update:showEmptyColumns': [show: boolean]
}>()

const controls = computed(() => viewControls(props.kind))
const all = computed(() => props.statuses ?? [])
const shown = (status: string) =>
  !props.visibleStatuses?.length || props.visibleStatuses.includes(status)
/** The last visible column cannot be hidden. */
const lastShown = (status: string) =>
  shown(status) && all.value.filter((entry) => shown(entry)).length === 1
const DENSITIES: Array<{ value: ViewDensity; label: string }> = [
  { value: 'comfortable', label: t('viewDisplay.comfortable') },
  { value: 'compact', label: t('viewDisplay.compact') },
]
const id = (suffix: string) => `${props.name}-${suffix}`
</script>

<template>
  <div class="grid gap-4">
    <div v-if="controls.density" class="grid gap-1">
      <p
        :id="id('density')"
        class="ds-caption mb-1 flex items-center gap-1.5 font-medium text-fg-secondary"
      >
        <Rows3 class="size-3.5" aria-hidden="true" />{{ t('viewDisplay.density') }}
      </p>
      <RadioGroup
        class="gap-1"
        :aria-labelledby="id('density')"
        :model-value="density"
        @update:model-value="
          emit('update:density', $event === 'compact' ? 'compact' : 'comfortable')
        "
      >
        <label
          v-for="entry in DENSITIES"
          :key="entry.value"
          class="flex min-h-8 cursor-pointer items-center gap-2"
        >
          <RadioGroupItem :value="entry.value" />{{ entry.label }}
        </label>
      </RadioGroup>
    </div>
    <div v-if="controls.children" class="grid gap-1">
      <p :id="id('children')" class="ds-caption mb-1 font-medium text-fg-secondary">
        {{ t('item.subitems') }}
      </p>
      <RadioGroup
        class="gap-1"
        :aria-labelledby="id('children')"
        :model-value="children"
        @update:model-value="emit('update:children', $event as ChildrenMode)"
      >
        <label
          v-for="entry in CHILDREN_MODES"
          :key="entry.mode"
          class="flex cursor-pointer items-start gap-2 py-1"
        >
          <RadioGroupItem class="mt-0.5" :value="entry.mode" />
          <span class="min-w-0"
            >{{ entry.label
            }}<span class="ds-caption block text-fg-tertiary">{{ entry.hint }}</span></span
          >
        </label>
      </RadioGroup>
    </div>
    <div v-if="controls.boardColumns && all.length" class="grid gap-1">
      <p :id="id('columns')" class="ds-caption mb-1 font-medium text-fg-secondary">
        {{ t('viewDisplay.statusColumns') }}
      </p>
      <div class="grid gap-0.5" role="group" :aria-labelledby="id('columns')">
        <label
          v-for="status in all"
          :key="status"
          class="flex min-h-8 min-w-0 cursor-pointer items-center gap-2"
        >
          <Checkbox
            :model-value="shown(status)"
            :disabled="lastShown(status)"
            @update:model-value="
              emit(
                'update:visibleStatuses',
                toggleVisibleStatus(all, visibleStatuses ?? [], status, $event === true),
              )
            "
          />
          <span class="min-w-0 truncate" :title="status">{{ status }}</span>
        </label>
      </div>
      <label class="mt-1 flex min-h-8 cursor-pointer items-center gap-2">
        <Checkbox
          :model-value="Boolean(showEmptyColumns)"
          @update:model-value="emit('update:showEmptyColumns', $event === true)"
        />
        {{ t('board.showEmpty') }}
      </label>
    </div>
    <label class="flex min-h-8 cursor-pointer items-center gap-2">
      <Checkbox
        :model-value="hideClosed"
        @update:model-value="emit('update:hideClosed', $event === true)"
      />
      {{ t('viewDisplay.hideClosed') }}
    </label>
  </div>
</template>
