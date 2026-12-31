<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import TypeChip from '@/components/ds/TypeChip.vue'
import Button from '@/components/ui/Button.vue'
import Modal from '@/components/ui/Modal.vue'
import type { TaskType, TaskTypeInput } from '@/lib/api'
import { TYPE_ICONS, typeIconComponent } from '@/lib/taskTypes'
import { SOLID_TONE, TONES, toneOf } from '@/lib/tones'
import { cn } from '@/lib/utils'
import { t } from '@/i18n'

/** Creation or change of a type: names, icon, color, default status, associated fields. */
const props = defineProps<{
  open: boolean
  type: TaskType | null
  busy?: boolean
  error?: string
}>()
const emit = defineEmits<{ close: []; submit: [input: TaskTypeInput] }>()

const name = ref('')
const singular = ref('')
const plural = ref('')
const icon = ref('check')
const color = ref('brand')
const description = ref('')
const status = ref('')
const fields = ref('')
const defaultForLists = ref(false)
const active = ref(true)

watch(
  () => [props.open, props.type] as const,
  ([open, type]) => {
    if (!open) return
    name.value = type?.name ?? ''
    singular.value = type && type.singularName !== type.name ? type.singularName : ''
    plural.value = type && type.pluralName !== type.name ? type.pluralName : ''
    icon.value = type?.icon || 'check'
    color.value = toneOf(type?.color) ?? 'brand'
    description.value = type?.description ?? ''
    status.value = type?.statuses[0] ?? ''
    fields.value = (type?.fields ?? []).join(', ')
    defaultForLists.value = type?.defaultForLists ?? false
    active.value = type?.active ?? true
  },
  { immediate: true },
)

const trimmed = computed(() => name.value.trim())
const preview = computed(() => ({
  label: singular.value.trim() || trimmed.value || t('itemType.name'),
  tone: toneOf(color.value) ?? ('brand' as const),
}))
const COLOR_LABEL: Record<string, string> = {
  brand: t('itemType.color.purple'),
  blue: t('itemType.color.blue'),
  cyan: t('itemType.color.cyan'),
  green: t('itemType.color.green'),
  amber: t('itemType.color.amber'),
  orange: t('itemType.color.orange'),
  red: t('itemType.color.red'),
  pink: t('itemType.color.pink'),
  slate: t('itemType.color.gray'),
}

function submit() {
  if (!trimmed.value || props.busy) return
  emit('submit', {
    name: trimmed.value,
    singularName: singular.value.trim() || trimmed.value,
    pluralName: plural.value.trim() || trimmed.value,
    icon: icon.value,
    color: color.value,
    description: description.value.trim(),
    statuses: status.value.trim() ? [status.value.trim()] : [],
    fields: fields.value
      .split(',')
      .map((entry) => entry.trim())
      .filter(Boolean),
    defaultForLists: defaultForLists.value,
    active: active.value,
  })
}
const input = 'h-10 w-full min-w-0 rounded-md border border-line-input bg-surface px-3'
</script>

<template>
  <Modal
    :open="open"
    :title="type ? t('itemType.edit', { name: type.name }) : t('bulk.newType')"
    :description="t('itemType.hint')"
    @close="emit('close')"
  >
    <form class="space-y-4" @submit.prevent="submit">
      <div class="rounded-lg border border-dashed border-line-strong p-3" aria-live="polite">
        <p class="ds-caption mb-1.5 text-fg-tertiary">{{ t('common.preview') }}</p>
        <TypeChip :name="preview.label" :icon="typeIconComponent(icon)" :tone="preview.tone" />
      </div>

      <label class="grid gap-1 text-sm">
        {{ t('common.name') }}
        <input v-model="name" autofocus required maxlength="60" :class="input" />
      </label>
      <div class="grid gap-3 sm:grid-cols-2">
        <label class="grid min-w-0 gap-1 text-sm">
          {{ t('itemType.singular') }}
          <input v-model="singular" maxlength="60" :placeholder="trimmed" :class="input" />
        </label>
        <label class="grid min-w-0 gap-1 text-sm">
          {{ t('itemType.plural') }}
          <input v-model="plural" maxlength="60" :placeholder="trimmed" :class="input" />
        </label>
      </div>

      <fieldset class="grid gap-1.5">
        <legend class="mb-1 text-sm">{{ t('common.icon') }}</legend>
        <div class="flex flex-wrap gap-1.5" role="group" :aria-label="t('viewTabs.icons')">
          <button
            v-for="entry in TYPE_ICONS"
            :key="entry.name"
            type="button"
            :aria-label="entry.label"
            :aria-pressed="icon === entry.name"
            :title="entry.label"
            :class="
              cn(
                'grid size-10 place-items-center rounded-lg border border-line-input hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none',
                icon === entry.name && 'border-line-brand bg-selected text-fg-brand',
              )
            "
            @click="icon = entry.name"
          >
            <component :is="entry.component" class="size-5" aria-hidden="true" />
          </button>
        </div>
      </fieldset>

      <fieldset class="grid gap-1.5">
        <legend class="mb-1 text-sm">{{ t('common.color') }}</legend>
        <div class="flex flex-wrap gap-1.5" role="radiogroup" :aria-label="t('itemType.colors')">
          <label
            v-for="tone in TONES"
            :key="tone"
            :class="
              cn(
                'flex h-9 cursor-pointer items-center gap-2 rounded-lg border border-line-input px-2.5 text-sm has-[:checked]:border-line-brand has-[:checked]:bg-selected has-[:focus-visible]:shadow-focus',
              )
            "
          >
            <input v-model="color" type="radio" name="type-color" :value="tone" class="sr-only" />
            <span :class="cn('size-3 rounded-full', SOLID_TONE[tone])" aria-hidden="true" />
            {{ COLOR_LABEL[tone] }}
          </label>
        </div>
      </fieldset>

      <label class="grid gap-1 text-sm">
        {{ t('common.description') }}
        <textarea
          v-model="description"
          rows="2"
          maxlength="300"
          class="w-full rounded-md border border-line-input bg-surface px-3 py-2"
        />
      </label>
      <div class="grid gap-3 sm:grid-cols-2">
        <label class="grid min-w-0 gap-1 text-sm">
          {{ t('itemType.defaultStatus') }}
          <input
            v-model="status"
            maxlength="60"
            :placeholder="t('itemTemplate.firstStatus')"
            :class="input"
          />
        </label>
        <label class="grid min-w-0 gap-1 text-sm">
          {{ t('itemType.fields') }}
          <input v-model="fields" :placeholder="t('itemType.fieldsPlaceholder')" :class="input" />
        </label>
      </div>
      <label class="flex items-center gap-2 text-sm">
        <input v-model="defaultForLists" type="checkbox" />
        {{ t('itemType.default') }}
      </label>
      <label class="flex items-center gap-2 text-sm">
        <input v-model="active" type="checkbox" />
        {{ t('itemType.active') }}
      </label>

      <p v-if="error" role="alert" class="text-sm text-fg-danger">{{ error }}</p>
      <div class="flex justify-end gap-2">
        <Button variant="outline" @click="emit('close')">{{ t('common.cancel') }}</Button>
        <Button type="submit" :disabled="busy || !trimmed">
          {{ busy ? t('common.saving') : type ? t('common.save') : t('itemType.create') }}
        </Button>
      </div>
    </form>
  </Modal>
</template>
