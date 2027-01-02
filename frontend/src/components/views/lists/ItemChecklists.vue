<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { ArrowDown, ArrowUp, CornerDownRight, ListChecks, Plus, Trash2 } from '@/components/icons'
import { Checkbox } from '@/components/ui/checkbox'
import Button from '@/components/ui/Button.vue'
import type { Checklist, ChecklistEntry } from '@/lib/api'
import { checklistProgress, localChecklistId, move } from '@/lib/checklists'
import { t } from '@/i18n'

/**
 * Without <form>: the component is also used inside the form of an item template. Checklists of the
 * item, below the description: one or more named lists of lines to check. Each change sends up the
 * full array; the panel saves it with the item.
 */
const props = defineProps<{
  readonly?: boolean
  /** Item template: no conversion to a sub-item, the lines stay unchecked. */
  template?: boolean
  /** Returns true only after the sub-item has been created and stored. */
  convertToSubitem?: (text: string) => Promise<boolean>
}>()
const checklists = defineModel<Checklist[]>({ required: true })

const drafts = ref<Record<string, string>>({})
const root = ref<HTMLElement | null>(null)
const total = computed(() => checklistProgress(checklists.value))

function update(index: number, change: (checklist: Checklist) => Checklist) {
  checklists.value = checklists.value.map((checklist, position) =>
    position === index ? change(checklist) : checklist,
  )
}
const updateEntries = (index: number, change: (entries: ChecklistEntry[]) => ChecklistEntry[]) =>
  update(index, (checklist) => ({ ...checklist, entries: change(checklist.entries ?? []) }))

async function addChecklist() {
  const id = localChecklistId()
  const name = checklists.value.length
    ? t('checklist.defaultName', { number: checklists.value.length + 1 })
    : t('checklist.one')
  checklists.value = [...checklists.value, { id, name, entries: [] }]
  await nextTick()
  root.value?.querySelector<HTMLInputElement>(`[data-new-entry="${id}"]`)?.focus()
}
function rename(index: number, name: string) {
  const trimmed = name.trim()
  if (trimmed) update(index, (checklist) => ({ ...checklist, name: trimmed }))
}
function removeChecklist(index: number) {
  checklists.value = checklists.value.filter((_, position) => position !== index)
}
function addEntry(index: number, checklist: Checklist) {
  const text = (drafts.value[checklist.id] ?? '').trim()
  if (!text) return
  updateEntries(index, (entries) => [...entries, { id: localChecklistId(), text, checked: false }])
  drafts.value = { ...drafts.value, [checklist.id]: '' }
}
const toggle = (index: number, entryId: string, checked: boolean) =>
  updateEntries(index, (entries) =>
    entries.map((entry) => (entry.id === entryId ? { ...entry, checked } : entry)),
  )
function editEntry(index: number, entryId: string, text: string) {
  const trimmed = text.trim()
  if (!trimmed) return
  updateEntries(index, (entries) =>
    entries.map((entry) => (entry.id === entryId ? { ...entry, text: trimmed } : entry)),
  )
}
const removeEntry = (index: number, entryId: string) =>
  updateEntries(index, (entries) => entries.filter((entry) => entry.id !== entryId))
const moveEntry = (index: number, from: number, to: number) =>
  updateEntries(index, (entries) => move(entries, from, to))
async function convert(index: number, entry: ChecklistEntry) {
  if (!props.convertToSubitem) return

  try {
    if (await props.convertToSubitem(entry.text)) removeEntry(index, entry.id)
  } catch {
    // Keep the line after an unexpected failure; it can be tried again.
  }
}
/** Alt+↑ / Alt+↓ moves the line, like in the lists. */
function onEntryKey(event: KeyboardEvent, index: number, position: number) {
  if (!event.altKey || (event.key !== 'ArrowUp' && event.key !== 'ArrowDown')) return
  event.preventDefault()
  moveEntry(index, position, position + (event.key === 'ArrowUp' ? -1 : 1))
}
const iconButton =
  'inline-flex size-7 shrink-0 items-center justify-center rounded-md text-fg-tertiary hover:bg-hover hover:text-fg-primary focus-visible:shadow-focus focus-visible:outline-none disabled:opacity-40'
const field =
  'ds-body-sm h-8 w-full min-w-0 rounded-md border border-transparent bg-transparent px-2 hover:border-line-input focus-visible:border-line-focus focus-visible:shadow-focus focus-visible:outline-none disabled:hover:border-transparent'
</script>

<template>
  <section ref="root" :aria-label="t('checklist.title')" class="grid gap-3">
    <h3 class="ds-heading flex items-center gap-1.5">
      <ListChecks class="size-3.5" aria-hidden="true" />{{ t('checklist.title') }}
      <span v-if="total.total" class="ds-caption font-normal text-fg-tertiary"
        >· {{ total.done }}/{{ total.total }}</span
      >
    </h3>

    <div
      v-for="(checklist, index) in checklists"
      :key="checklist.id"
      class="grid gap-1 rounded-lg border border-line-subtle p-2"
      :aria-label="t('checklist.defaultName', { number: checklist.name })"
      role="group"
    >
      <div class="flex items-center gap-1">
        <input
          :value="checklist.name"
          :aria-label="t('checklist.name', { name: checklist.name })"
          :disabled="props.readonly"
          maxlength="200"
          :class="[field, 'font-medium']"
          @change="rename(index, ($event.target as HTMLInputElement).value)"
        />
        <span class="ds-caption shrink-0 text-fg-tertiary"
          >{{ checklistProgress([checklist]).done }}/{{
            checklistProgress([checklist]).total
          }}</span
        >
        <button
          v-if="!props.readonly"
          type="button"
          :class="iconButton"
          :aria-label="t('checklist.delete', { name: checklist.name })"
          :title="t('checklist.delete', { name: checklist.name })"
          @click="removeChecklist(index)"
        >
          <Trash2 class="size-3.5" aria-hidden="true" />
        </button>
      </div>

      <ul class="grid gap-0.5">
        <li
          v-for="(entry, position) in checklist.entries"
          :key="entry.id"
          class="group flex items-center gap-1"
        >
          <Checkbox
            v-if="!props.template"
            :model-value="entry.checked"
            :disabled="props.readonly"
            :aria-label="t('checklist.check', { name: entry.text })"
            class="mx-1.5"
            @update:model-value="toggle(index, entry.id, $event === true)"
          />
          <input
            :value="entry.text"
            :aria-label="t('checklist.line', { name: entry.text })"
            :disabled="props.readonly"
            maxlength="500"
            :class="[field, entry.checked ? 'text-fg-tertiary line-through' : '']"
            @change="editEntry(index, entry.id, ($event.target as HTMLInputElement).value)"
            @keydown="onEntryKey($event, index, position)"
          />
          <template v-if="!props.readonly">
            <span
              class="flex shrink-0 items-center opacity-100 sm:opacity-0 sm:group-focus-within:opacity-100 sm:group-hover:opacity-100"
            >
              <button
                type="button"
                :class="iconButton"
                :disabled="position === 0"
                :aria-label="t('common.moveUpNamed', { name: entry.text })"
                :title="t('checklist.moveUp')"
                @click="moveEntry(index, position, position - 1)"
              >
                <ArrowUp class="size-3.5" aria-hidden="true" />
              </button>
              <button
                type="button"
                :class="iconButton"
                :disabled="position === checklist.entries.length - 1"
                :aria-label="t('common.moveDownNamed', { name: entry.text })"
                :title="t('checklist.moveDown')"
                @click="moveEntry(index, position, position + 1)"
              >
                <ArrowDown class="size-3.5" aria-hidden="true" />
              </button>
              <button
                v-if="!props.template && props.convertToSubitem"
                type="button"
                :class="iconButton"
                :aria-label="t('checklist.convertNamed', { name: entry.text })"
                :title="t('checklist.convert')"
                @click="convert(index, entry)"
              >
                <CornerDownRight class="size-3.5" aria-hidden="true" />
              </button>
              <button
                type="button"
                :class="iconButton"
                :aria-label="t('common.deleteNamed', { name: entry.text })"
                :title="t('checklist.deleteLine')"
                @click="removeEntry(index, entry.id)"
              >
                <Trash2 class="size-3.5" aria-hidden="true" />
              </button>
            </span>
          </template>
        </li>
      </ul>

      <div v-if="!props.readonly" class="flex items-center gap-1 pl-1">
        <Plus class="mx-1 size-3.5 shrink-0 text-fg-tertiary" aria-hidden="true" />
        <input
          v-model="drafts[checklist.id]"
          :data-new-entry="checklist.id"
          :aria-label="t('checklist.newLine', { name: checklist.name })"
          :placeholder="t('checklist.addLine')"
          maxlength="500"
          enterkeyhint="done"
          :class="field"
          @keydown.enter.prevent="addEntry(index, checklist)"
        />
      </div>
    </div>

    <div v-if="!props.readonly">
      <Button variant="outline" size="sm" @click="addChecklist">
        <Plus class="size-3.5" aria-hidden="true" />{{ t('checklist.add') }}
      </Button>
    </div>
    <p v-else-if="!checklists.length" class="ds-body-sm text-fg-tertiary">
      {{ t('checklist.empty') }}
    </p>
  </section>
</template>
