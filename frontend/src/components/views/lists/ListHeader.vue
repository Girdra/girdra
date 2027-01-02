<script setup lang="ts">
import { Pencil, Settings2 } from '@/components/icons'
import GitHubActionsPanel from '@/components/views/lists/GitHubActionsPanel.vue'
import ViewControlBar from '@/components/views/lists/ViewControlBar.vue'
import ViewsBar from '@/components/views/lists/ViewsBar.vue'
import type { useListViews } from '@/composables/useListViews'
import { useAuth } from '@/composables/useAuth'
import type { OrganizationField, OrganizationList, OrganizationListCommand } from '@/lib/api'
import { t } from '@/i18n'

/**
 * Header of a list: a row of view tabs (with the commands and settings of the list on the right),
 * then the toolbar of the view.
 */
const props = defineProps<{
  list: OrganizationList
  views: ReturnType<typeof useListViews>
  statuses: string[]
  /** Statuses of the list in workflow order (columns of the Board). */
  listStatuses?: string[]
  types: string[]
  fields: OrganizationField[]
  busy?: boolean
}>()
const emit = defineEmits<{
  editList: []
  settings: []
  addView: []
  saveAsNew: []
  saveTemplate: [viewId: string]
  addField: []
  copyLink: [viewId: string]
  export: []
  command: [command: OrganizationListCommand]
}>()
const views = props.views
// A member reads and filters; only administrators organize the list and its views.
const { isAdmin } = useAuth()
const ghost =
  'ds-body-sm inline-flex h-7 shrink-0 items-center gap-1.5 rounded-md px-2 text-fg-secondary hover:bg-hover hover:text-foreground focus-visible:shadow-focus focus-visible:outline-none disabled:opacity-50 max-sm:min-h-11 max-sm:min-w-11 max-sm:justify-center'
const {
  tabs: viewTabs,
  activeId: activeViewId,
  state: viewState,
  search,
  notice: viewNotice,
  busy: viewBusy,
  dirty: viewDirty,
  canSave: canSaveView,
  isProtected: viewProtected,
  autosave: viewAutosave,
  autosaveStatus: viewAutosaveStatus,
  modifiedIds: viewModifiedIds,
} = views
</script>

<template>
  <div class="-mx-4 border-b border-line-subtle px-4 sm:-mx-6 sm:px-6">
    <div class="flex min-w-0 items-center gap-1">
      <div class="min-w-0 flex-1">
        <ViewsBar
          :tabs="viewTabs"
          :active-id="activeViewId"
          :busy="viewBusy"
          :modified-ids="viewModifiedIds"
          :autosave-ids="views.autosaveViewIds.value"
          :readonly="!isAdmin"
          @select="views.open"
          @add="emit('addView')"
          @rename="views.rename"
          @icon="views.setIcon"
          @toggle-pin="views.togglePinned"
          @toggle-default="views.toggleDefault"
          @toggle-protected="views.toggleProtected"
          @duplicate="views.duplicate"
          @save-template="(id) => emit('saveTemplate', id)"
          @move="views.move"
          @move-to-start="views.moveToStart"
          @copy-link="(id) => emit('copyLink', id)"
          @export="emit('export')"
          @remove="views.remove"
          @autosave="views.setAutosaveFor"
        />
      </div>
      <div class="flex shrink-0 items-center gap-0.5" :title="list.description || undefined">
        <button
          v-for="command in (list.commands ?? []).filter(
            (entry) => !entry.archived && ['create-item', 'apply-view'].includes(entry.kind),
          )"
          :key="command.id"
          type="button"
          :class="ghost"
          :disabled="busy"
          @click="emit('command', command)"
        >
          {{ command.label }}
        </button>
        <button v-if="isAdmin" type="button" :class="ghost" @click="emit('editList')">
          <Pencil class="size-3.5" aria-hidden="true" /><span class="max-lg:sr-only">{{
            t('hierarchy.list.edit')
          }}</span>
        </button>
        <button v-if="isAdmin" type="button" :class="ghost" @click="emit('settings')">
          <Settings2 class="size-3.5" aria-hidden="true" /><span class="max-lg:sr-only">{{
            t('common.settings')
          }}</span>
        </button>
      </div>
    </div>
  </div>
  <div>
    <ViewControlBar
      v-model:state="viewState"
      v-model:search="search"
      :statuses="statuses"
      :types="types"
      :fields="fields"
      :dirty="viewDirty"
      :can-save="canSaveView"
      :readonly="!isAdmin"
      :is-protected="viewProtected"
      :autosave="viewAutosave"
      :autosave-status="viewAutosaveStatus"
      :list-statuses="listStatuses"
      :busy="viewBusy"
      @save="views.save"
      @save-as-new="emit('saveAsNew')"
      @revert="views.revert"
      @autosave="views.setAutosave"
      @add-field="emit('addField')"
    >
      <template #leading>
        <GitHubActionsPanel v-if="isAdmin" :list-id="list.id" compact />
      </template>
    </ViewControlBar>
    <!--
      Short-lived message (it goes away by itself): laid over the content, it does not shift the
      list.
    -->
    <div class="relative h-0">
      <p
        v-if="viewNotice"
        role="status"
        aria-live="polite"
        class="ds-caption absolute top-0 right-0 z-10 max-w-full truncate rounded-md bg-inverse px-2 py-1 text-fg-inverse shadow-md"
      >
        {{ viewNotice }}
      </p>
    </div>
  </div>
</template>
