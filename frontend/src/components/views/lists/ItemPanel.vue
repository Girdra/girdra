<script setup lang="ts">
import { computed, ref, defineAsyncComponent, onBeforeUnmount, onMounted, watch } from 'vue'
import {
  Bell,
  Calendar,
  CalendarClock,
  Check,
  ChevronLeft,
  CircleDot,
  Shapes,
  ChevronRight,
  CornerDownRight,
  LoaderCircle,
  Maximize2,
  PanelRight,
  Plus,
  Square,
  X,
  Link2,
  MessageSquare,
  UsersRound,
} from '@/components/icons'
import SelectField from '@/components/ds/SelectField.vue'
import StatusIcon from '@/components/ds/StatusIcon.vue'
import PublicIdCopy from '@/components/ds/PublicIdCopy.vue'
import ItemRecurrence from '@/components/views/lists/ItemRecurrence.vue'
import ItemPullRequests from '@/components/views/lists/ItemPullRequests.vue'
import ItemLinksPanel from '@/components/views/lists/ItemLinksPanel.vue'
import ItemChecklists from '@/components/views/lists/ItemChecklists.vue'
import AttachmentPanel from '@/components/documents/AttachmentPanel.vue'
import FieldCell from '@/components/views/lists/FieldCell.vue'
import FieldTypeIcon from '@/components/views/lists/FieldTypeIcon.vue'
import { fieldDraft, fieldLabel } from '@/lib/customFields'
import ItemTypeChip from '@/components/views/lists/ItemTypeChip.vue'
import DateField from '@/components/views/lists/DateField.vue'
import { useProductivityPreferences } from '@/composables/useProductivityPreferences'
import AssigneePicker from '@/components/views/lists/AssigneePicker.vue'
import { useTaskTypes } from '@/composables/useTaskTypes'
import { belongsToType, findTaskType, typeStyle } from '@/lib/taskTypes'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import Button from '@/components/ui/Button.vue'
import { Switch } from '@/components/ui/switch'
import Modal from '@/components/ui/Modal.vue'
import type { ItemOpenMode, ListStatus, OrganizationField, OrganizationItem } from '@/lib/api'
import { itemTitle } from '@/lib/listViews'
import { sourceActionLabel, sourcePath, sourceUnavailableLabel } from '@/lib/sourceLinks'
import { statusKind } from '@/lib/statusKind'
import { TEXT_TONE, toneOf } from '@/lib/tones'
import { dueAtFromInputValue, dueAtInputValue } from '@/lib/itemDueAt'
import type { SaveState } from '@/composables/useItemPanel'
import type { GirdraNotification } from '@/types/api'
import { canEdit } from '@/lib/access'
import { useAuth } from '@/composables/useAuth'
import { useMentionCandidates } from '@/composables/useMentionCandidates'
import {
  archiveItemComment,
  createItemComment,
  listItemLinkHistory,
  listItemComments,
  api as girdraApi,
  updateItemComment,
  type ItemComment,
  type ItemLinkHistory,
} from '@/lib/api'
import { t } from '@/i18n'
import { formatDate } from '@/i18n/format'

// The editor (Tiptap) is loaded on demand to keep the list views light.
const MarkdownEditor = defineAsyncComponent(() => import('@/components/ui/MarkdownEditor.vue'))

type Crumb = { label: string; to?: string }

/**
 * Open item: side panel, dialog or full screen, with the same content. Changes are saved
 * automatically (`state` tells the progress); a version conflict keeps the draft.
 */
const props = defineProps<{
  open: boolean
  mode: ItemOpenMode
  statuses: ListStatus[]
  fields: OrganizationField[]
  types: string[]
  /** Projection list: the status cannot be changed there. */
  readonly: boolean
  state: SaveState
  dirty?: boolean
  error: string
  crumbs: Crumb[]
  parent?: OrganizationItem | undefined
  children: OrganizationItem[]
  notifications: GirdraNotification[]
  position: { index: number; total: number }
  /** Archived item: read only, can be restored. */
  archived?: boolean
  /** Converts a checklist line to a sub-item and confirms that it was stored. */
  convertChecklistEntry?: (text: string) => Promise<boolean>
}>()
const draft = defineModel<OrganizationItem | null>('draft', { required: true })
const emit = defineEmits<{
  close: []
  field: [field: OrganizationField, raw: string]
  navigate: [delta: -1 | 1]
  mode: [mode: ItemOpenMode]
  chooseParent: []
  openItem: [item: OrganizationItem]
  addChild: [title: string]
  retry: []
  restore: []
  attachmentsChanged: []
}>()

const newChild = ref('')
const comments = ref<ItemComment[]>([])
const itemLinkHistory = ref<ItemLinkHistory[]>([])
const nextCommentCursor = ref('')
const loadingComments = ref(false)
const loadingMoreComments = ref(false)
const commentsLoadGeneration = ref(0)
const commentText = ref('')
const commentThread = ref<'internal' | 'public'>('internal')
const commentQuery = ref('')
const commentError = ref('')
const activityFilter = ref<'comments' | 'history' | 'all'>('all')
const panelTab = ref<'activity' | 'comments' | 'links'>(
  localStorage.getItem('girdra:item-panel-tab') === 'links' ? 'links' : 'activity',
)
const itemLinkCount = ref(0)
const editingComment = ref<string | null>(null)
const commentDraft = ref('')
const dueTimeZone = Intl.DateTimeFormat().resolvedOptions().timeZone
const invalidDueAt = ref(false)
const { all: configuredTypes } = useTaskTypes()
const currentType = computed(() => findTaskType(configuredTypes.value, draft.value?.type ?? ''))
const currentStyle = computed(() => typeStyle(configuredTypes.value, draft.value?.type ?? ''))
const typeFields = computed(() =>
  props.fields.filter((field) => belongsToType(currentType.value, field.name)),
)
const listFields = computed(() =>
  props.fields.filter((field) => !belongsToType(currentType.value, field.name)),
)
const orderedFields = computed(() => {
  const seen = new Set<string>()
  return [...typeFields.value, ...listFields.value].filter((field) => {
    if (seen.has(field.id)) return false
    seen.add(field.id)
    return true
  })
})
const typeOptions = computed(() => {
  const names =
    props.types.includes(draft.value?.type ?? '') || !draft.value?.type
      ? props.types
      : [...props.types, draft.value.type]
  return names.map((name) => ({ name, label: typeStyle(configuredTypes.value, name).label }))
})
const linked = computed(() => Boolean(draft.value?.sourceRef))
// A member only changes what is shared with them for editing; a parent row is only a path. Members
// who can see the item, suggested after an “@” in a comment.
const mentionCandidates = useMentionCandidates(
  computed(() => (props.open ? draft.value?.id : undefined)),
)
const locked = computed(
  () =>
    props.readonly ||
    linked.value ||
    props.archived === true ||
    !canEdit(draft.value) ||
    Boolean(draft.value?.accessPath),
)
const { isAdmin } = useAuth()
const orphan = computed(() => Boolean(draft.value?.parentId) && !props.parent)
const unsavedWarning = computed(() => props.state === 'error')
const dueTimeInput = ref('')
watch(
  () => dueAtInputValue(draft.value?.dueAt).slice(11, 16),
  (time) => {
    dueTimeInput.value = time
  },
  { immediate: true },
)
function updateDueAt(day: string, time: string) {
  if (!draft.value) return
  const next = { ...draft.value }
  if (!day) {
    invalidDueAt.value = false
    delete next.dueAt
    draft.value = next
    return
  }
  const dueAt = dueAtFromInputValue(`${day}T${time || '00:00'}`)
  if (dueAt === null) {
    invalidDueAt.value = true
    return
  }
  invalidDueAt.value = false
  if (dueAt) next.dueAt = dueAt
  else delete next.dueAt
  draft.value = next
}
function updateDueTimeInput(event: Event) {
  const input = event.target as HTMLInputElement
  dueTimeInput.value = input.value
}
function commitDueTimeInput() {
  if (!draft.value || !dueDay.value) return
  updateDueAt(dueDay.value, dueTimeInput.value)
  if (invalidDueAt.value) {
    // Do not persist browser-generated intermediate values (for example 00:00
    // while a user is typing an hour in a DST gap).
    dueTimeInput.value = dueAtInputValue(draft.value.dueAt).slice(11, 16)
  }
}
const dueDay = computed({
  get: () => dueAtInputValue(draft.value?.dueAt).slice(0, 10),
  set: (day: string) => {
    updateDueAt(day, dueTimeInput.value)
  },
})
const assigneesModel = computed({
  get: () => draft.value?.assignees ?? [],
  set: (assignees: string[]) => {
    if (draft.value) draft.value = { ...draft.value, assignees }
  },
})
const statusColor = (name: string) => props.statuses.find((status) => status.name === name)
const kindOf = (item: OrganizationItem) => statusKind(props.statuses, item.status)
const saveStatus = computed(() =>
  props.dirty || props.state === 'saving'
    ? t('panel.saving')
    : props.state === 'queued'
      ? t('panel.waitingSync')
      : props.state === 'saved'
        ? t('common.saved')
        : '',
)

function updateField(field: OrganizationField, value: import('@/lib/api').CustomValue | null) {
  const raw = value?.relation
    ? JSON.stringify(value.relation)
    : field.type === 'checkbox'
      ? String(value?.checkbox === true)
      : fieldDraft(value ?? undefined)
  fieldError.value = ''
  emit('field', field, raw)
}
const fieldError = ref('')
function submitChild() {
  const title = newChild.value.trim()
  if (!title) return
  emit('addChild', title)
  newChild.value = ''
}
const MODES: Array<{ mode: ItemOpenMode; label: string; icon: typeof PanelRight }> = [
  { mode: 'panel', label: t('hierarchy.openMode.panel'), icon: PanelRight },
  { mode: 'modal', label: t('hierarchy.openMode.modal'), icon: Square },
  { mode: 'fullscreen', label: t('hierarchy.openMode.fullscreen'), icon: Maximize2 },
]
// Controls without a frame at rest: the frame appears on hover and focus.
const control =
  'ds-body-sm h-11 w-full min-w-0 rounded-md border border-transparent bg-transparent px-2 hover:border-line-input focus-visible:border-line-focus focus-visible:shadow-focus focus-visible:outline-none disabled:text-fg-secondary disabled:hover:border-transparent sm:h-8 dark:bg-transparent dark:hover:bg-hover'
const editorBox =
  'ds-body w-full rounded-lg border border-line-subtle bg-surface px-3 py-2 hover:border-line-input focus-within:border-line-focus focus-within:shadow-focus'
const label = 'ds-body-sm flex min-h-8 items-center gap-2 text-fg-tertiary'
/** Dialog and full screen: two columns, details on the left and activity on the right. */
const { preferences, setActivityVisible } = useProductivityPreferences()
const showActivity = computed(() => preferences.value.activityVisible)
const split = computed(() => showActivity.value)
function hasOpenBlockingOverlay() {
  return [
    ...document.querySelectorAll<HTMLElement>(
      '[role="dialog"][data-state="open"], [role="alertdialog"][data-state="open"], [role="listbox"][data-state="open"], [role="menu"][data-state="open"]',
    ),
  ].some((dialog) => dialog.getAttribute('aria-modal') !== 'false')
}
function closePanelOnWindowEscape(event: KeyboardEvent) {
  if (
    event.key !== 'Escape' ||
    event.defaultPrevented ||
    !props.open ||
    props.mode !== 'panel' ||
    hasOpenBlockingOverlay()
  )
    return

  event.preventDefault()
  emit('close')
}
const dateAndTime = (iso?: string) =>
  iso ? formatDate(iso, { dateStyle: 'medium', timeStyle: 'short' }) : ''
const itemLinkKindLabel = (kind: ItemLinkHistory['kind']) =>
  ({
    related: t('links.kind.related'),
    blocks: t('links.dependency'),
    duplicate: t('links.kind.duplicate'),
    web: t('links.webLink'),
  })[kind]
onMounted(() => window.addEventListener('keydown', closePanelOnWindowEscape))

// The votes of visitors are counted by the portal; the panel only shows them.
const portalVotes = ref(0)
watch(
  () => draft.value?.id,
  async (id) => {
    portalVotes.value = 0
    if (!id || !isAdmin.value) return
    try {
      const totals = await girdraApi.portalVoteTotals()
      if (draft.value?.id === id) portalVotes.value = totals.votes[id] ?? 0
    } catch {
      portalVotes.value = 0
    }
  },
  { immediate: true },
)
onBeforeUnmount(() => window.removeEventListener('keydown', closePanelOnWindowEscape))
async function loadComments(cursor = '') {
  const generation = ++commentsLoadGeneration.value
  const loadingFirstPage = cursor === ''
  if (loadingFirstPage) {
    nextCommentCursor.value = ''
    loadingComments.value = true
  }
  if (!props.open || !draft.value?.id) {
    comments.value = []
    nextCommentCursor.value = ''
    loadingComments.value = false
    loadingMoreComments.value = false
    return
  }
  try {
    const page = await listItemComments(draft.value.id, commentQuery.value, false, cursor)
    if (generation !== commentsLoadGeneration.value) return
    comments.value = cursor ? [...comments.value, ...(page.items ?? [])] : (page.items ?? [])
    nextCommentCursor.value = page.nextCursor ?? ''
    commentError.value = ''
  } catch {
    if (generation === commentsLoadGeneration.value) {
      commentError.value = t('panel.commentsLoadFailed')
    }
  } finally {
    if (generation === commentsLoadGeneration.value) {
      loadingComments.value = false
      loadingMoreComments.value = false
    }
  }
}

async function loadMoreComments() {
  if (!nextCommentCursor.value || loadingComments.value || loadingMoreComments.value) return
  loadingMoreComments.value = true
  await loadComments(nextCommentCursor.value)
}

async function loadLinkHistory() {
  if (!props.open || !draft.value?.id || !isAdmin.value) {
    itemLinkHistory.value = []
    return
  }
  try {
    itemLinkHistory.value = (await listItemLinkHistory(draft.value.id)) ?? []
  } catch {
    itemLinkHistory.value = []
  }
}

async function submitComment() {
  if (!draft.value || !commentText.value.trim()) return
  // A public comment is read by everybody: the team confirms it first.
  if (commentThread.value === 'public' && !window.confirm(t('panel.publicConfirm'))) return
  try {
    await createItemComment(draft.value.id, commentText.value, commentThread.value)
    commentText.value = ''
    commentThread.value = 'internal'
    await loadComments()
  } catch {
    commentError.value = t('panel.commentAddFailed')
  }
}

async function saveComment(comment: ItemComment) {
  try {
    await updateItemComment(comment, commentDraft.value)
    editingComment.value = null
    await loadComments()
  } catch {
    commentError.value = t('panel.commentUpdateFailed')
  }
}

async function removeComment(comment: ItemComment) {
  try {
    await archiveItemComment(comment)
    await loadComments()
  } catch {
    commentError.value = t('panel.commentArchiveFailed')
  }
}

function beginEditComment(comment: ItemComment) {
  editingComment.value = comment.id
  commentDraft.value = comment.body
}

function selectPanelTab(tab: 'activity' | 'comments' | 'links') {
  panelTab.value = tab
  // The search belongs to the comments tab: the other tabs never show a filtered list.
  if (tab !== 'comments') commentQuery.value = ''
  if (tab === 'comments') activityFilter.value = 'comments'
  if (tab === 'activity') activityFilter.value = 'all'
}

watch(
  () => [props.open, draft.value?.id, commentQuery.value],
  () => {
    loadComments()
    loadLinkHistory()
  },
  { immediate: true, flush: 'sync' },
)
watch(panelTab, (value) => localStorage.setItem('girdra:item-panel-tab', value))
</script>

<template>
  <Modal
    :open="open"
    :title="t('item.details')"
    :description="draft?.title"
    :size="mode === 'fullscreen' ? 'fullscreen' : 'wide'"
    :placement="mode === 'panel' ? 'right' : 'center'"
    :non-modal="mode === 'panel'"
    :resize-key="mode === 'panel' ? 'girdra:item-panel-width' : undefined"
    bare
    focus-title
    roomy
    :persistent="unsavedWarning"
    @close="emit('close')"
  >
    <div v-if="draft" class="item-panel-container flex min-h-full flex-col bg-background">
      <header
        class="sticky top-0 z-10 flex flex-wrap items-center gap-2 border-b border-line-subtle bg-background/95 px-4 py-2 backdrop-blur sm:px-5"
      >
        <nav
          :aria-label="t('panel.location')"
          class="ds-caption min-w-0 flex-1 basis-full text-fg-tertiary sm:basis-0"
        >
          <ol class="flex min-w-0 flex-wrap items-center gap-x-1">
            <li
              v-for="(crumb, index) in crumbs"
              :key="index"
              class="flex min-w-0 items-center gap-1"
            >
              <span v-if="index" aria-hidden="true">/</span>
              <RouterLink
                v-if="crumb.to"
                :to="crumb.to"
                class="max-w-32 truncate hover:text-foreground"
                >{{ crumb.label }}</RouterLink
              >
              <span v-else class="max-w-32 truncate" :title="crumb.label">{{ crumb.label }}</span>
            </li>
            <li v-if="parent" class="flex min-w-0 items-center gap-1">
              <span aria-hidden="true">/</span>
              <button
                type="button"
                class="max-w-40 truncate hover:text-foreground hover:underline focus-visible:shadow-focus focus-visible:outline-none"
                :title="t('panel.openParent', { title: itemTitle(parent) })"
                :aria-label="t('panel.openParent', { title: itemTitle(parent) })"
                @click="emit('openItem', parent)"
              >
                {{ itemTitle(parent) }}
              </button>
            </li>
          </ol>
        </nav>
        <div
          class="pointer-events-none grid size-5 shrink-0 place-items-center text-fg-tertiary"
          role="status"
          aria-live="polite"
        >
          <LoaderCircle
            v-if="dirty || state === 'saving'"
            class="size-3.5 animate-spin"
            aria-hidden="true"
          />
          <CalendarClock v-else-if="state === 'queued'" class="size-3.5" aria-hidden="true" />
          <Check v-else-if="state === 'saved'" class="size-3.5" aria-hidden="true" />
          <span class="sr-only">{{ saveStatus }}</span>
        </div>
        <div class="flex items-center gap-0.5" role="group" :aria-label="t('panel.itemNavigation')">
          <Button
            variant="ghost"
            size="icon"
            class="size-9 sm:size-8"
            :aria-label="t('panel.previous')"
            :disabled="position.index <= 0"
            @click="emit('navigate', -1)"
          >
            <ChevronLeft class="size-4" aria-hidden="true" />
          </Button>
          <Button
            variant="ghost"
            size="icon"
            class="size-9 sm:size-8"
            :aria-label="t('panel.next')"
            :disabled="position.index < 0 || position.index >= position.total - 1"
            @click="emit('navigate', 1)"
          >
            <ChevronRight class="size-4" aria-hidden="true" />
          </Button>
        </div>
        <div class="flex items-center gap-0.5" role="group" :aria-label="t('panel.openMode')">
          <Button
            v-for="entry in MODES"
            :key="entry.mode"
            variant="ghost"
            size="icon"
            :class="['size-9 sm:size-8', mode === entry.mode && 'bg-selected text-fg-brand']"
            :aria-label="entry.label"
            :aria-pressed="mode === entry.mode"
            :title="entry.label"
            @click="emit('mode', entry.mode)"
          >
            <component :is="entry.icon" class="size-4" aria-hidden="true" />
          </Button>
        </div>
        <Button
          variant="ghost"
          size="icon"
          :class="['size-9 sm:size-8', showActivity && 'bg-selected text-fg-brand']"
          :aria-label="t('panel.toggleActivity')"
          :aria-expanded="showActivity"
          @click="setActivityVisible(!showActivity)"
        >
          <MessageSquare class="size-4" aria-hidden="true" />
        </Button>
        <Button
          variant="ghost"
          size="icon"
          class="size-9 sm:size-8"
          :aria-label="t('common.close')"
          @click="emit('close')"
        >
          <X class="size-4" aria-hidden="true" />
        </Button>
      </header>

      <div :class="['item-panel-body flex-1', split && 'is-split']">
        <div :class="['item-panel-main min-w-0 space-y-5 p-4 sm:p-5', split && 'lg:px-8 lg:py-6']">
          <InlineAlert v-if="state === 'error'" variant="error" :title="t('panel.saveFailed')">
            {{ error }}
            <template #action>
              <Button size="sm" variant="outline" @click="emit('retry')">{{
                t('common.retry')
              }}</Button>
            </template>
          </InlineAlert>
          <InlineAlert v-if="archived" variant="warning" :title="t('panel.archived')">
            {{ t('panel.archivedHint') }}
            <template #action>
              <Button size="sm" variant="outline" @click="emit('restore')">{{
                t('common.restore')
              }}</Button>
            </template>
          </InlineAlert>
          <InlineAlert v-if="linked" variant="info" :title="t('panel.linkedSource')">
            <template v-if="sourcePath(draft)">
              {{ t('panel.linkedSourceHint') }}
            </template>
            <template v-else>{{ sourceUnavailableLabel(draft) }}</template>
            <template v-if="sourcePath(draft)" #action>
              <RouterLink
                :to="sourcePath(draft)!"
                class="ds-body-sm font-medium text-fg-brand hover:underline"
                >{{ sourceActionLabel(draft) }}</RouterLink
              >
            </template>
          </InlineAlert>
          <InlineAlert v-if="orphan" variant="warning" :title="t('panel.parentUnavailable')">
            {{ t('panel.parentUnavailableHint') }}
          </InlineAlert>

          <div class="space-y-1">
            <ItemTypeChip :name="draft.type" />
            <div v-if="draft.publicId"><PublicIdCopy :public-id="draft.publicId" /></div>
            <p
              v-if="portalVotes > 0"
              class="ds-caption text-fg-secondary"
              data-testid="portal-votes"
            >
              {{ t('panel.portalVotes') }}: {{ portalVotes }}
            </p>
            <label class="sr-only" for="item-title">{{ t('common.title') }}</label>
            <input
              id="item-title"
              v-model="draft.title"
              required
              maxlength="200"
              :readonly="locked"
              class="ds-title-lg w-full rounded-md border border-transparent bg-transparent px-1 py-1 font-bold hover:border-line-input focus-visible:border-line-focus focus-visible:shadow-focus focus-visible:outline-none read-only:hover:border-transparent"
            />
          </div>

          <section
            :aria-label="t('panel.properties')"
            class="item-panel-properties is-split grid items-start gap-x-3 gap-y-1"
          >
            <label :class="[label, 'min-h-6']" for="item-status"
              ><CircleDot class="size-3.5 shrink-0" aria-hidden="true" />{{
                t('common.status')
              }}</label
            >
            <div class="flex min-w-0 items-center gap-2">
              <StatusIcon
                :kind="kindOf(draft)"
                :tone="toneOf(statusColor(draft.status)?.color)"
                decorative
              />
              <SelectField
                id="item-status"
                v-model="draft.status"
                :options="[
                  { value: '', label: t('status.none'), disabled: true },
                  ...statuses.map((status) => ({ value: status.name, label: status.name })),
                  ...(draft.status && !statuses.some((status) => status.name === draft!.status)
                    ? [{ value: draft.status, label: draft.status }]
                    : []),
                ]"
                :class="control"
                :disabled="readonly || locked"
              />
            </div>

            <label :class="[label, 'min-h-6']" for="item-type"
              ><Shapes class="size-3.5 shrink-0" aria-hidden="true" />{{ t('common.type') }}</label
            >
            <div class="flex min-w-0 items-center gap-2">
              <component
                :is="currentStyle.icon"
                :class="['size-4 shrink-0', TEXT_TONE[currentStyle.tone]]"
                aria-hidden="true"
              />
              <SelectField
                id="item-type"
                v-model="draft.type"
                :options="
                  typeOptions.map((option) => ({ value: option.name, label: option.label }))
                "
                :class="control"
                :disabled="locked"
              />
            </div>

            <span :class="[label, 'min-h-6']"
              ><UsersRound class="size-3.5 shrink-0" aria-hidden="true" />{{
                t('item.assignees')
              }}</span
            >
            <div class="min-w-0">
              <AssigneePicker
                v-model="assigneesModel"
                :item-id="draft.id"
                :item-title="draft.title"
                :disabled="locked || Boolean(draft.offlinePending)"
              />
            </div>

            <label :class="[label, 'min-h-6']" for="item-due"
              ><Calendar class="size-3.5 shrink-0" aria-hidden="true" />{{
                t('item.dueDate')
              }}</label
            >
            <div class="min-w-0">
              <div class="grid min-w-0 grid-cols-[minmax(9rem,1fr)_8rem] items-center gap-2">
                <DateField
                  id="item-due"
                  v-model="dueDay"
                  :label="t('item.dueDate')"
                  :class="[control, 'min-w-0 w-full']"
                  :disabled="locked"
                />
                <input
                  id="item-due-time"
                  :value="dueTimeInput"
                  type="time"
                  :class="[control, 'min-w-0 w-full']"
                  :disabled="locked || !dueDay"
                  :aria-label="t('panel.dueTime')"
                  :aria-invalid="invalidDueAt"
                  :aria-describedby="invalidDueAt ? 'item-due-error' : undefined"
                  @input="updateDueTimeInput"
                  @blur="commitDueTimeInput"
                />
              </div>
              <p class="ds-caption text-fg-tertiary">
                {{ t('panel.localTime', { timeZone: dueTimeZone }) }}
              </p>
              <p
                v-if="invalidDueAt"
                id="item-due-error"
                role="alert"
                class="ds-caption text-danger"
              >
                {{ t('panel.ambiguousTime') }}
              </p>
            </div>

            <span :class="[label, 'min-h-6']"
              ><CornerDownRight class="size-3.5 shrink-0" aria-hidden="true" />{{
                t('item.parent')
              }}</span
            >
            <div class="flex min-w-0 items-center gap-2">
              <button
                type="button"
                :class="[control, 'flex items-center gap-1.5 text-left hover:bg-hover']"
                :disabled="locked"
                @click="emit('chooseParent')"
              >
                <CornerDownRight class="size-3.5 shrink-0 text-ic-secondary" aria-hidden="true" />
                <span class="min-w-0 truncate" :title="parent ? itemTitle(parent) : undefined">{{
                  parent
                    ? itemTitle(parent)
                    : orphan
                      ? t('panel.parentUnavailable')
                      : t('item.noParent')
                }}</span>
              </button>
            </div>
            <template v-for="field in orderedFields" :key="field.id">
              <label :class="[label, 'min-h-6']" :for="`field-${field.id}`">
                <FieldTypeIcon :type="field.type" />
                <span class="truncate" :title="field.name">{{ fieldLabel(field) }}</span>
              </label>
              <FieldCell
                :id="`field-${field.id}`"
                :field="field"
                :value="draft.fields?.[field.id]"
                :item-label="draft.title"
                :readonly="locked"
                @change="updateField(field, $event)"
                @invalid="fieldError = $event"
              />
            </template>
          </section>

          <section>
            <h3 class="ds-heading mb-2">{{ t('common.description') }}</h3>
            <MarkdownEditor
              id="item-description"
              v-model="draft.description"
              :label="t('common.description')"
              :placeholder="t('panel.addDescription')"
              :readonly="locked || draft.syncSnapshotPartial === true"
              :class="editorBox"
            />
          </section>

          <p v-if="fieldError" role="alert" class="ds-caption text-danger">{{ fieldError }}</p>

          <!-- Attachments, recurrence, pull requests and links are not shared with members yet. -->

          <ItemChecklists
            :model-value="draft.checklists ?? []"
            :readonly="locked"
            :convert-to-subitem="props.convertChecklistEntry"
            @update:model-value="draft.checklists = $event"
          />

          <AttachmentPanel
            v-if="isAdmin"
            :owner="{ ownerType: 'item', itemId: draft.id }"
            :parent-version="draft.version"
            :disabled="locked"
            @changed="emit('attachmentsChanged')"
          />

          <ItemRecurrence
            v-if="isAdmin && !linked && !archived"
            :item="draft"
            :statuses="statuses"
            :readonly="locked"
          />

          <section :aria-label="t('item.subitems')">
            <h3 class="ds-heading mb-2">
              {{ t('item.subitems') }}<span v-if="children.length"> · {{ children.length }}</span>
            </h3>
            <ul v-if="children.length" class="mb-2 grid gap-1">
              <li v-for="child in children" :key="child.id">
                <button
                  type="button"
                  class="ds-body-sm flex min-h-9 w-full items-center gap-2 rounded-lg border border-line-subtle px-2 text-left hover:bg-hover focus-visible:shadow-focus focus-visible:outline-none"
                  @click="emit('openItem', child)"
                >
                  <StatusIcon
                    :kind="kindOf(child)"
                    :tone="toneOf(statusColor(child.status)?.color)"
                    decorative
                  />
                  <span class="min-w-0 flex-1 truncate" :title="itemTitle(child)">{{
                    itemTitle(child)
                  }}</span>
                  <span class="ds-caption shrink-0 text-fg-tertiary">{{ child.status }}</span>
                </button>
              </li>
            </ul>
            <form v-if="!locked" class="flex gap-2" @submit.prevent="submitChild">
              <label class="sr-only" for="item-child">{{ t('panel.newSubitem') }}</label>
              <input
                id="item-child"
                v-model="newChild"
                :placeholder="t('panel.addSubitem')"
                maxlength="200"
                :class="control"
              />
              <Button type="submit" variant="outline" size="sm" :disabled="!newChild.trim()">
                <Plus class="size-3.5" aria-hidden="true" />{{ t('common.add') }}
              </Button>
            </form>
            <p v-else-if="!children.length" class="ds-body-sm text-fg-tertiary">
              {{ t('panel.noSubitems') }}
            </p>
          </section>

          <section v-if="isAdmin" :aria-label="t('panel.githubBadges')" class="grid gap-2">
            <label class="ds-body-sm flex min-h-9 items-center justify-between gap-3">
              <span>{{ t('panel.showPullRequestBadges') }}</span>
              <Switch
                :model-value="draft.showPullRequestBadge ?? true"
                :disabled="locked"
                :aria-label="t('panel.showPullRequestBadges')"
                @update:model-value="draft.showPullRequestBadge = $event"
              />
            </label>
            <ItemPullRequests
              v-if="draft.showPullRequestBadge ?? true"
              :item-id="draft.id"
              :public-id="draft.publicId"
            />
          </section>

          <section v-if="notifications.length" :aria-label="t('panel.linkedNotifications')">
            <h3 class="ds-heading mb-2 flex items-center gap-1.5">
              <Bell class="size-3.5" aria-hidden="true" />{{ t('panel.linkedNotifications') }}
            </h3>
            <ul class="grid gap-1">
              <li
                v-for="notification in notifications"
                :key="notification.id"
                class="ds-body-sm rounded-lg border border-line-subtle px-3 py-2"
              >
                <p class="font-medium break-words">{{ notification.title }}</p>
                <p class="ds-caption text-fg-tertiary">{{ dateAndTime(notification.createdAt) }}</p>
              </li>
            </ul>
          </section>
        </div>
        <section
          v-if="showActivity"
          :class="[
            'item-panel-activity border-t border-line-subtle bg-subtle/40 p-4 sm:p-5',
            split && 'lg:border-t-0 lg:border-l',
          ]"
        >
          <div class="mb-3 flex flex-wrap gap-1" role="tablist" :aria-label="t('panel.sideViews')">
            <Button
              role="tab"
              :aria-selected="panelTab === 'comments'"
              size="sm"
              :variant="panelTab === 'comments' ? 'secondary' : 'ghost'"
              @click="selectPanelTab('comments')"
              >{{ t('panel.comments') }}</Button
            >
            <Button
              role="tab"
              :aria-selected="panelTab === 'activity'"
              size="sm"
              :variant="panelTab === 'activity' ? 'secondary' : 'ghost'"
              @click="selectPanelTab('activity')"
              >{{ t('panel.activity') }}</Button
            >
            <Button
              v-if="isAdmin"
              role="tab"
              :aria-selected="panelTab === 'links'"
              size="sm"
              :variant="panelTab === 'links' ? 'secondary' : 'ghost'"
              @click="selectPanelTab('links')"
            >
              <Link2 class="size-3.5" aria-hidden="true" />
              {{ t('links.title') }}
              <span class="ds-caption" :aria-label="t('panel.linkCount')">{{ itemLinkCount }}</span>
            </Button>
          </div>
          <ItemLinksPanel
            v-if="isAdmin && panelTab === 'links' && draft"
            :item-id="draft.id"
            :list-id="draft.listId"
            :disabled="locked"
            :parent="parent"
            :children="children"
            @open-item="emit('openItem', $event)"
            @count="itemLinkCount = $event"
          />
          <template v-else>
            <h3 class="ds-heading mb-3">
              {{ panelTab === 'comments' ? t('panel.comments') : t('panel.activity') }}
            </h3>
            <div
              v-if="panelTab === 'activity'"
              class="mb-3 flex flex-wrap gap-1"
              :aria-label="t('panel.filterActivity')"
            >
              <Button
                size="sm"
                :variant="activityFilter === 'all' ? 'secondary' : 'ghost'"
                @click="activityFilter = 'all'"
                >{{ t('panel.all') }}</Button
              >
              <Button
                size="sm"
                :variant="activityFilter === 'history' ? 'secondary' : 'ghost'"
                @click="activityFilter = 'history'"
                >{{ t('panel.history') }}</Button
              >
            </div>
            <section
              v-if="activityFilter !== 'history'"
              :aria-label="t('panel.comments')"
              class="grid gap-3"
            >
              <label v-if="panelTab === 'comments'" class="grid gap-1">
                <span class="ds-caption text-fg-secondary">{{ t('panel.searchComments') }}</span>
                <input
                  v-model="commentQuery"
                  class="ds-body-sm h-9 rounded-md border border-line-input bg-background px-2"
                  type="search"
                  :placeholder="t('common.searchAction')"
                />
              </label>
              <p v-if="commentError" role="alert" class="ds-caption text-danger">
                {{ commentError }}
              </p>
              <ul class="grid gap-2">
                <li
                  v-for="comment in comments"
                  :key="comment.id"
                  class="rounded-lg border p-3"
                  :class="
                    comment.visibility === 'public' ? 'border-line-brand' : 'border-line-subtle'
                  "
                  :data-thread="comment.visibility === 'public' ? 'public' : 'internal'"
                >
                  <p
                    class="ds-caption mb-1 font-medium"
                    :class="
                      comment.visibility === 'public' ? 'text-foreground' : 'text-fg-tertiary'
                    "
                  >
                    {{
                      comment.visibility === 'public'
                        ? t('panel.threadPublic')
                        : t('panel.threadInternal')
                    }}
                  </p>
                  <template v-if="editingComment === comment.id">
                    <MarkdownEditor
                      v-model="commentDraft"
                      :class="editorBox"
                      :label="t('panel.editComment')"
                      :mentions="mentionCandidates"
                    />
                    <div class="mt-2 flex gap-2">
                      <Button size="sm" @click="saveComment(comment)">{{
                        t('common.save')
                      }}</Button>
                      <Button size="sm" variant="ghost" @click="editingComment = null">{{
                        t('common.cancel')
                      }}</Button>
                    </div>
                  </template>
                  <template v-else>
                    <MarkdownEditor
                      :model-value="comment.body"
                      class="ds-body"
                      :label="t('panel.comment')"
                      readonly
                    />
                    <p class="ds-caption mt-2 text-fg-tertiary">
                      {{ comment.visitor ? comment.visitor.login : comment.author }} ·
                      {{ dateAndTime(comment.createdAt) }}
                    </p>
                    <div v-if="!locked" class="mt-2 flex gap-2">
                      <Button
                        v-if="!comment.visitor"
                        size="sm"
                        variant="ghost"
                        @click="beginEditComment(comment)"
                        >{{ t('common.edit') }}</Button
                      >
                      <Button size="sm" variant="ghost" @click="removeComment(comment)">{{
                        t('common.archive')
                      }}</Button>
                    </div>
                  </template>
                </li>
                <li v-if="comments.length === 0" class="ds-caption text-fg-tertiary">
                  {{ t('panel.noComments') }}
                </li>
              </ul>
              <Button
                v-if="nextCommentCursor"
                size="sm"
                variant="ghost"
                :disabled="loadingComments || loadingMoreComments"
                @click="loadMoreComments"
                >{{ t('panel.loadMore') }}</Button
              >
              <form v-if="!locked" class="grid gap-2" @submit.prevent="submitComment">
                <MarkdownEditor
                  id="item-comment"
                  :class="editorBox"
                  v-model="commentText"
                  :label="t('panel.addComment')"
                  :placeholder="t('panel.commentPlaceholder')"
                  :mentions="mentionCandidates"
                />
                <div class="flex flex-wrap items-center justify-between gap-2">
                  <fieldset class="flex items-center gap-3" data-testid="comment-thread">
                    <legend class="sr-only">{{ t('panel.threadLabel') }}</legend>
                    <label class="ds-caption flex items-center gap-1">
                      <input v-model="commentThread" type="radio" value="internal" />
                      {{ t('panel.threadInternal') }}
                    </label>
                    <label class="ds-caption flex items-center gap-1">
                      <input v-model="commentThread" type="radio" value="public" />
                      {{ t('panel.threadPublic') }}
                    </label>
                  </fieldset>
                  <Button size="sm" type="submit" :disabled="!commentText.trim()">{{
                    t('panel.postComment')
                  }}</Button>
                </div>
                <p class="ds-caption text-fg-tertiary">
                  {{
                    commentThread === 'public'
                      ? t('panel.threadPublicHint')
                      : t('panel.threadInternalHint')
                  }}
                </p>
              </form>
            </section>
            <dl
              v-if="activityFilter !== 'comments'"
              class="ds-caption mt-4 grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 text-fg-secondary"
            >
              <template v-if="draft.createdAt">
                <dt>{{ t('panel.created') }}</dt>
                <dd>{{ dateAndTime(draft.createdAt) }}</dd>
              </template>
              <template v-if="draft.updatedAt">
                <dt>{{ t('panel.updated') }}</dt>
                <dd>{{ dateAndTime(draft.updatedAt) }}</dd>
              </template>
            </dl>
            <section
              v-if="itemLinkHistory.length && activityFilter !== 'comments'"
              :aria-label="t('panel.linkHistory')"
              class="mt-4"
            >
              <h4 class="ds-caption mb-1 font-semibold">{{ t('panel.linkHistory') }}</h4>
              <ul class="grid gap-1">
                <li
                  v-for="(event, index) in itemLinkHistory"
                  :key="`${event.linkId}-${event.action}-${event.at}-${index}`"
                  class="ds-caption text-fg-secondary"
                >
                  {{
                    event.action === 'created'
                      ? t('panel.linkAdded')
                      : event.action === 'updated'
                        ? t('panel.linkUpdated')
                        : t('panel.linkRemoved')
                  }}
                  · {{ itemLinkKindLabel(event.kind) }} · {{ event.actor }} ·
                  {{ dateAndTime(event.at) }}
                </li>
              </ul>
            </section>
          </template>
        </section>
      </div>
    </div>
  </Modal>
</template>

<style scoped>
.item-panel-container {
  container-type: inline-size;
}

.item-panel-properties {
  grid-template-columns: minmax(0, 1fr);
}

@container (min-width: 52rem) {
  .item-panel-body.is-split {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 20rem;
    align-items: start;
  }

  .item-panel-body.is-split .item-panel-activity {
    position: sticky;
    top: 3.5rem;
    max-height: calc(90dvh - 3.5rem);
    overflow-y: auto;
  }
}

@container (min-width: 40rem) {
  .item-panel-properties {
    grid-template-columns: minmax(0, 8rem) minmax(0, 1fr);
  }
}

@container (min-width: 64rem) {
  .item-panel-properties.is-split {
    grid-template-columns: minmax(0, 7rem) minmax(0, 1fr) minmax(0, 7rem) minmax(0, 1fr);
  }
}
</style>
