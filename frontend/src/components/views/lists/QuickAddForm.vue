<script setup lang="ts">
import { onMounted, ref } from 'vue'
import SelectField from '@/components/ds/SelectField.vue'
import { listItemPrefixes } from '@/lib/api'
import { useTaskTypes } from '@/composables/useTaskTypes'
import { t } from '@/i18n'
/** Quick add of an item: title, type (suggested from the list) and button. */
defineProps<{ types: string[]; busy: boolean; defaultPrefix?: string }>()
const { labelOf } = useTaskTypes()
const title = defineModel<string>('title', { required: true })
const type = defineModel<string>('type', { required: true })
const prefix = defineModel<string>('prefix', { default: '' })
const prefixes = ref<string[]>([])
onMounted(async () => {
  prefixes.value = await listItemPrefixes().catch(() => [])
})
const emit = defineEmits<{ submit: [] }>()
</script>

<template>
  <form class="flex gap-2" :aria-label="t('quickAdd.label')" @submit.prevent="emit('submit')">
    <label class="sr-only" for="quick-add-title">{{ t('nav.newItem.title') }}</label>
    <input
      id="quick-add-title"
      v-model="title"
      required
      :placeholder="t('quickAdd.placeholder')"
      class="ds-body-sm h-8 min-w-0 flex-1 rounded-md border border-line-subtle bg-surface px-2.5 placeholder:text-fg-tertiary hover:border-line-input focus-visible:border-line-focus focus-visible:shadow-focus focus-visible:outline-none"
    />
    <label class="sr-only" for="quick-add-type">{{ t('item.type') }}</label>
    <SelectField
      v-if="types.length"
      id="quick-add-type"
      v-model="type"
      :aria-label="t('item.type')"
      class="hidden h-8 w-32 sm:flex"
      :options="types.map((choice) => ({ value: choice, label: labelOf(choice) }))"
    />
    <input
      v-else
      id="quick-add-type"
      v-model="type"
      :aria-label="t('item.type')"
      class="ds-body-sm hidden h-8 w-32 rounded-md border border-line-subtle bg-surface px-2.5 sm:block"
    />
    <SelectField
      v-if="prefixes.length > 1"
      v-model="prefix"
      :aria-label="t('quickAdd.prefix')"
      class="h-8 w-auto"
      :options="[
        {
          value: '',
          label: defaultPrefix
            ? t('quickAdd.defaultPrefix', { prefix: defaultPrefix })
            : t('quickAdd.noDefaultPrefix'),
        },
        ...prefixes
          .filter((value) => value !== defaultPrefix)
          .map((value) => ({ value, label: value })),
      ]"
    />
    <button
      type="submit"
      :disabled="busy || !title.trim()"
      class="ds-button h-8 shrink-0 rounded-md bg-primary px-3 text-primary-foreground hover:bg-brand-hover disabled:opacity-50"
    >
      {{ busy ? t('common.adding') : t('common.add') }}
    </button>
  </form>
</template>
