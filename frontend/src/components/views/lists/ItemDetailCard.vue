<script setup lang="ts">
import { defineAsyncComponent } from 'vue'
import Card from '@/components/ui/Card.vue'
import FieldCell from '@/components/views/lists/FieldCell.vue'
import type { CustomValue, OrganizationField, OrganizationItem } from '@/lib/api'
import { itemStatus, itemTitle } from '@/lib/listViews'
import { sourceActionLabel, sourcePath, sourceUnavailableLabel } from '@/lib/sourceLinks'
import { useTaskTypes } from '@/composables/useTaskTypes'
import { t } from '@/i18n'

// The editor (Tiptap) is loaded on demand to keep the list views light.
const MarkdownEditor = defineAsyncComponent(() => import('@/components/ui/MarkdownEditor.vue'))

/** Summary of the selected item, shown below the view while its panel is closed. */
defineProps<{ item: OrganizationItem; fields: OrganizationField[]; editable: boolean }>()
const { labelOf } = useTaskTypes()
const emit = defineEmits<{
  change: [field: OrganizationField, value: CustomValue | null]
  invalid: [message: string]
}>()
</script>

<template>
  <Card class="space-y-3 p-4" :aria-label="t('item.details')">
    <div class="flex flex-wrap items-start justify-between gap-3">
      <div>
        <p class="text-xs uppercase tracking-wide text-muted-foreground">{{ t('item.details') }}</p>
        <h3 class="text-lg font-semibold">{{ itemTitle(item) }}</h3>
        <p class="text-sm text-muted-foreground">
          {{ item.type ? labelOf(item.type) : t('common.item') }} ·
          {{ itemStatus(item) || t('status.none') }}
        </p>
      </div>
      <RouterLink
        v-if="sourcePath(item)"
        :to="sourcePath(item)!"
        class="rounded-md border px-3 py-2 text-sm text-primary"
        >{{ sourceActionLabel(item) }}</RouterLink
      >
      <span v-else-if="item.sourceRef" class="text-sm text-muted-foreground">{{
        sourceUnavailableLabel(item)
      }}</span>
    </div>
    <MarkdownEditor
      v-if="item.description"
      :model-value="item.description"
      :label="t('common.description')"
      readonly
      class="text-sm"
    />
    <dl v-if="fields.length" class="grid gap-2 sm:grid-cols-2">
      <div v-for="field in fields" :key="field.id" class="rounded border px-3 py-2">
        <dt class="text-xs text-muted-foreground">{{ field.name }}</dt>
        <dd class="text-sm">
          <FieldCell
            :field="field"
            :value="item.fields?.[field.id]"
            :item-label="itemTitle(item)"
            :readonly="!editable"
            @change="(value) => emit('change', field, value)"
            @invalid="emit('invalid', $event)"
          />
        </dd>
      </div>
    </dl>
  </Card>
</template>
