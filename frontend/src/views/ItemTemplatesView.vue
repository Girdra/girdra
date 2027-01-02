<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Archive, ArchiveRestore, Copy, Pencil, Plus } from '@/components/icons'
import WorkspaceScopeSelect from '@/components/views/settings/WorkspaceScopeSelect.vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import SkeletonRow from '@/components/ds/SkeletonRow.vue'
import ItemTemplateDialog from '@/components/views/settings/ItemTemplateDialog.vue'
import Button from '@/components/ui/Button.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import { useLiveRefresh } from '@/composables/useLiveUpdates'
import { useItemTemplates } from '@/composables/useItemTemplates'
import { useTaskTypes } from '@/composables/useTaskTypes'
import type { ItemTemplate, ItemTemplateInput } from '@/lib/api'
import { provenanceLabel } from '@/lib/itemTemplates'
import { typeChoices } from '@/lib/taskTypes'
import { t } from '@/i18n'

/** Settings › Item templates: create, change (new version), duplicate, archive. */
const templates = useItemTemplates()
const taskTypes = useTaskTypes()
const editing = ref<ItemTemplate | null>(null)
const dialogOpen = ref(false)
const busy = ref(false)
const showArchived = ref(false)
useLiveRefresh(() => {
  void templates.load()
  void taskTypes.load()
})

onMounted(() => {
  void templates.load()
  void taskTypes.load()
})
const types = computed(() => typeChoices(taskTypes.all.value, []))

function openCreate() {
  editing.value = null
  dialogOpen.value = true
}
function openEdit(template: ItemTemplate) {
  editing.value = template
  dialogOpen.value = true
}
async function submit(input: ItemTemplateInput) {
  busy.value = true
  const saved = editing.value
    ? await templates.save(editing.value, input)
    : await templates.create(input)
  busy.value = false
  if (saved) dialogOpen.value = false
}
const summary = (template: ItemTemplate) =>
  [
    template.itemType && taskTypes.labelOf(template.itemType),
    template.defaultStatus && t('itemType.statusSummary', { status: template.defaultStatus }),
    template.fields.length && t('field.count', { count: template.fields.length }),
  ]
    .filter(Boolean)
    .join(' · ')
</script>

<template>
  <div class="mx-auto max-w-4xl space-y-5">
    <header class="flex flex-wrap items-end justify-between gap-4">
      <div class="min-w-0">
        <RouterLink
          to="/settings"
          class="ds-caption inline-flex min-h-11 items-center text-fg-secondary hover:underline"
          >{{ t('common.backToSettings') }}</RouterLink
        >
        <h2 class="ds-title-md mt-1">{{ t('settings.itemTemplates.title') }}</h2>
        <p class="ds-body-sm max-w-xl text-fg-secondary">
          {{ t('itemTemplate.pageHint') }}
        </p>
      </div>
      <Button @click="openCreate"
        ><Plus class="size-4" aria-hidden="true" />{{ t('itemTemplate.new') }}</Button
      >
    </header>

    <WorkspaceScopeSelect />

    <InlineAlert v-if="templates.error.value" variant="error" :title="t('common.loadFailed')">
      {{ templates.error.value }}
      <template #action>
        <Button size="sm" variant="outline" @click="templates.load(true)">{{
          t('common.retry')
        }}</Button>
      </template>
    </InlineAlert>
    <InlineAlert v-if="templates.notice.value && !dialogOpen" variant="warning" dismissible>
      {{ templates.notice.value }}
    </InlineAlert>

    <SkeletonRow v-if="templates.loading.value && !templates.loaded.value" :count="3" />
    <EmptyState
      v-else-if="templates.loaded.value && !templates.active.value.length"
      kind="first-use"
      :title="t('itemTemplate.empty')"
      :description="t('itemTemplate.emptyHint')"
    >
      <Button @click="openCreate">{{ t('itemTemplate.createAction') }}</Button>
    </EmptyState>

    <ul v-else class="grid gap-2" :aria-label="t('settings.itemTemplates.title')">
      <li
        v-for="template in templates.active.value"
        :key="template.id"
        class="flex min-w-0 flex-wrap items-center gap-3 rounded-xl border border-line-subtle bg-surface p-3"
      >
        <div class="min-w-0 flex-1 basis-56">
          <p class="ds-body-sm-strong break-words">
            {{ template.name }}
            <span class="ds-caption font-normal text-fg-tertiary">{{
              t('itemTemplate.rowDetails', {
                version: template.version,
                origin: provenanceLabel(template),
              })
            }}</span>
          </p>
          <p class="ds-caption break-words text-fg-tertiary">
            {{ template.description || summary(template) }}
          </p>
        </div>
        <div class="flex items-center gap-0.5">
          <Button
            variant="ghost"
            size="icon"
            class="size-8"
            :aria-label="t('common.editNamed', { name: template.name })"
            @click="openEdit(template)"
          >
            <Pencil class="size-4" aria-hidden="true" />
          </Button>
          <Button
            variant="ghost"
            size="icon"
            class="size-8"
            :aria-label="t('itemMenu.duplicateNamed', { name: template.name })"
            @click="templates.duplicate(template)"
          >
            <Copy class="size-4" aria-hidden="true" />
          </Button>
          <Button
            variant="ghost"
            size="icon"
            class="size-8"
            :aria-label="t('common.archiveNamed', { name: template.name })"
            @click="templates.archive(template)"
          >
            <Archive class="size-4" aria-hidden="true" />
          </Button>
        </div>
      </li>
    </ul>

    <section
      v-if="templates.archived.value.length"
      :aria-label="t('itemTemplate.archivedTitle')"
      class="space-y-2"
    >
      <button
        type="button"
        class="ds-body-sm font-medium text-fg-secondary hover:underline"
        :aria-expanded="showArchived"
        @click="showArchived = !showArchived"
      >
        {{
          showArchived
            ? t('itemTemplate.hideArchived', { number: templates.archived.value.length })
            : t('itemTemplate.showArchived', { number: templates.archived.value.length })
        }}
      </button>
      <ul v-if="showArchived" class="grid gap-2">
        <li
          v-for="template in templates.archived.value"
          :key="template.id"
          class="flex items-center gap-3 rounded-xl border border-dashed border-line-subtle p-3"
        >
          <span class="ds-body-sm min-w-0 flex-1 truncate text-fg-secondary">{{
            template.name
          }}</span>
          <Button
            variant="outline"
            size="sm"
            :aria-label="t('archive.restoreNamed', { name: template.name })"
            @click="templates.restore(template)"
          >
            <ArchiveRestore class="size-3.5" aria-hidden="true" />{{ t('common.restore') }}
          </Button>
        </li>
      </ul>
    </section>

    <ItemTemplateDialog
      :open="dialogOpen"
      :template="editing"
      :types="types"
      :busy="busy"
      :error="templates.notice.value"
      @close="dialogOpen = false"
      @submit="submit"
    />
  </div>
</template>
