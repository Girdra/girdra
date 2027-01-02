<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Archive, ArchiveRestore, ArrowDown, ArrowUp, Pencil, Plus } from '@/components/icons'
import TypeChip from '@/components/ds/TypeChip.vue'
import WorkspaceScopeSelect from '@/components/views/settings/WorkspaceScopeSelect.vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import SkeletonRow from '@/components/ds/SkeletonRow.vue'
import TaskTypeDialog from '@/components/views/settings/TaskTypeDialog.vue'
import RetireTaskTypeDialog from '@/components/views/settings/RetireTaskTypeDialog.vue'
import Button from '@/components/ui/Button.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import { useLiveRefresh } from '@/composables/useLiveUpdates'
import { useTaskTypes } from '@/composables/useTaskTypes'
import type { TaskType, TaskTypeInput } from '@/lib/api'
import { BASE_TASK_TYPE_NAME, typeIconComponent } from '@/lib/taskTypes'
import { toneOf } from '@/lib/tones'
import { t } from '@/i18n'

type RetiringType =
  | { kind: 'configured'; source: TaskType }
  | { kind: 'base'; source: Pick<TaskType, 'id' | 'name' | 'defaultForLists'> }

/** Settings › Item types: names, icon, color, default status, fields, order, archiving. */
const types = useTaskTypes()
useLiveRefresh(() => void types.load())
const editing = ref<TaskType | null>(null)
const retiring = ref<RetiringType | null>(null)
const dialogOpen = ref(false)
const busy = ref(false)
const showArchived = ref(false)
const baseTaskSource = {
  id: 'legacy:task',
  name: BASE_TASK_TYPE_NAME,
  defaultForLists: true,
} as const

const STARTERS: TaskTypeInput[] = [
  {
    name: t('itemType.starter.task'),
    singularName: t('itemType.starter.task'),
    pluralName: t('itemType.starter.tasks'),
    icon: 'check',
    color: 'brand',
    defaultForLists: true,
  },
  {
    name: t('itemType.starter.bug'),
    singularName: t('itemType.starter.bug'),
    pluralName: t('itemType.starter.bugs'),
    icon: 'bug',
    color: 'red',
  },
  {
    name: t('itemType.starter.story'),
    singularName: t('itemType.starter.story'),
    pluralName: t('itemType.starter.stories'),
    icon: 'file-text',
    color: 'blue',
  },
  {
    name: t('itemType.starter.idea'),
    singularName: t('itemType.starter.idea'),
    pluralName: t('itemType.starter.ideas'),
    icon: 'lightbulb',
    color: 'amber',
  },
]

onMounted(() => void types.load())
const list = computed(() => types.configured.value)
const hasConfiguredBaseTask = computed(() =>
  types.all.value.some((type) => type.name === BASE_TASK_TYPE_NAME),
)
const retireTargets = computed(() =>
  types.active.value.filter(
    (type) => retiring.value?.kind !== 'configured' || type.id !== retiring.value.source.id,
  ),
)

function openCreate() {
  editing.value = null
  dialogOpen.value = true
}
function openEdit(type: TaskType) {
  editing.value = type
  dialogOpen.value = true
}
async function submit(input: TaskTypeInput) {
  busy.value = true
  const saved = editing.value ? await types.save(editing.value, input) : await types.create(input)
  busy.value = false
  if (saved) dialogOpen.value = false
}
async function retireType(targetTypeId: string) {
  if (!retiring.value) return
  busy.value = true
  const saved =
    retiring.value.kind === 'base'
      ? await types.replaceBaseTaskType(targetTypeId)
      : await types.retire(retiring.value.source, targetTypeId)
  busy.value = false
  if (saved) retiring.value = null
}
async function createStarters() {
  busy.value = true
  for (const starter of STARTERS) await types.create(starter)
  busy.value = false
}
const defaultStatus = (type: TaskType) => type.statuses[0]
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
        <h2 class="ds-title-md mt-1">{{ t('settings.itemTypes.title') }}</h2>
        <p class="ds-body-sm max-w-xl text-fg-secondary">
          {{ t('itemType.pageHint') }}
        </p>
      </div>
      <Button @click="openCreate"
        ><Plus class="size-4" aria-hidden="true" />{{ t('itemType.new') }}</Button
      >
    </header>

    <WorkspaceScopeSelect />

    <section
      v-if="types.loaded.value && !hasConfiguredBaseTask"
      class="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-line-subtle bg-surface p-3"
      :aria-label="t('itemType.baseMissing')"
    >
      <div class="min-w-0 flex-1">
        <h3 class="ds-body-sm-strong">
          {{ t('itemType.baseValue', { name: BASE_TASK_TYPE_NAME }) }}
        </h3>
        <p class="ds-caption text-fg-secondary">
          {{ t('itemType.baseHint') }}
        </p>
      </div>
      <Button
        variant="outline"
        :disabled="busy"
        @click="retiring = { kind: 'base', source: baseTaskSource }"
      >
        {{ t('itemType.baseMap') }}
      </Button>
    </section>

    <InlineAlert v-if="types.error.value" variant="error" :title="t('common.loadFailed')">
      {{ types.error.value }}
      <template #action>
        <Button size="sm" variant="outline" @click="types.load(true)">{{
          t('common.retry')
        }}</Button>
      </template>
    </InlineAlert>
    <InlineAlert v-if="types.notice.value" variant="warning" dismissible>
      {{ types.notice.value }}
    </InlineAlert>

    <SkeletonRow v-if="types.loading.value && !types.loaded.value" :count="4" />
    <EmptyState
      v-else-if="types.loaded.value && !list.length"
      kind="first-use"
      :title="t('itemType.empty')"
      :description="t('itemType.emptyHint')"
    >
      <Button :disabled="busy" @click="createStarters">
        {{ t('itemType.addCommon') }}
      </Button>
      <Button variant="outline" @click="openCreate">{{ t('itemType.createAction') }}</Button>
    </EmptyState>

    <ul v-else class="grid gap-2" :aria-label="t('settings.itemTypes.title')">
      <li
        v-for="(type, index) in list"
        :key="type.id"
        class="flex min-w-0 flex-wrap items-center gap-3 rounded-xl border border-line-subtle bg-surface p-3"
      >
        <TypeChip
          :name="type.singularName || type.name"
          :icon="typeIconComponent(type.icon)"
          :tone="toneOf(type.color) ?? 'slate'"
        />
        <div class="min-w-0 flex-1 basis-48">
          <p class="ds-body-sm-strong truncate" :title="type.name">
            {{ type.name }}
            <span v-if="!type.active" class="ds-caption font-normal text-fg-tertiary">{{
              t('itemType.inactiveSuffix')
            }}</span>
            <span v-if="type.defaultForLists" class="ds-caption font-normal text-fg-brand">{{
              t('itemType.defaultSuffix')
            }}</span>
          </p>
          <p class="ds-caption truncate text-fg-tertiary" :title="type.description">
            {{ type.description || t('itemType.pluralValue', { name: type.pluralName }) }}
            <template v-if="defaultStatus(type)">
              {{ t('itemType.statusSuffix', { name: defaultStatus(type) }) }}</template
            >
            <template v-if="type.fields.length">
              {{ t('itemType.fieldsSuffix', { count: type.fields.length }) }}</template
            >
          </p>
        </div>
        <div class="flex items-center gap-0.5">
          <Button
            variant="ghost"
            size="icon"
            class="size-8"
            :aria-label="t('common.moveUpNamed', { name: type.name })"
            :disabled="index === 0"
            @click="types.move(type, -1)"
          >
            <ArrowUp class="size-4" aria-hidden="true" />
          </Button>
          <Button
            variant="ghost"
            size="icon"
            class="size-8"
            :aria-label="t('common.moveDownNamed', { name: type.name })"
            :disabled="index === list.length - 1"
            @click="types.move(type, 1)"
          >
            <ArrowDown class="size-4" aria-hidden="true" />
          </Button>
          <Button
            variant="ghost"
            size="icon"
            class="size-8"
            :aria-label="t('common.editNamed', { name: type.name })"
            @click="openEdit(type)"
          >
            <Pencil class="size-4" aria-hidden="true" />
          </Button>
          <Button
            variant="ghost"
            size="icon"
            class="size-8"
            :aria-label="t('common.removeNamed', { name: type.name })"
            @click="retiring = { kind: 'configured', source: type }"
          >
            <Archive class="size-4" aria-hidden="true" />
          </Button>
        </div>
      </li>
    </ul>

    <section
      v-if="types.archived.value.length"
      :aria-label="t('itemType.archivedTitle')"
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
            ? t('itemType.hideArchived', { number: types.archived.value.length })
            : t('itemType.showArchived', { number: types.archived.value.length })
        }}
      </button>
      <ul v-if="showArchived" class="grid gap-2">
        <li
          v-for="type in types.archived.value"
          :key="type.id"
          class="flex items-center gap-3 rounded-xl border border-dashed border-line-subtle p-3"
        >
          <span class="ds-body-sm min-w-0 flex-1 truncate text-fg-secondary">{{ type.name }}</span>
          <Button
            variant="outline"
            size="sm"
            :aria-label="t('archive.restoreNamed', { name: type.name })"
            @click="types.restore(type)"
          >
            <ArchiveRestore class="size-3.5" aria-hidden="true" />{{ t('common.restore') }}
          </Button>
        </li>
      </ul>
    </section>

    <TaskTypeDialog
      :open="dialogOpen"
      :type="editing"
      :busy="busy"
      :error="types.notice.value"
      @close="dialogOpen = false"
      @submit="submit"
    />
    <RetireTaskTypeDialog
      :open="Boolean(retiring)"
      :source="retiring?.source ?? null"
      :unconfigured-source="retiring?.kind === 'base'"
      :targets="retireTargets"
      :busy="busy"
      :error="types.notice.value"
      @close="retiring = null"
      @submit="retireType"
    />
  </div>
</template>
