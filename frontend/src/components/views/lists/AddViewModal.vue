<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { FileStack, Search, Trash2 } from '@/components/icons'
import Button from '@/components/ui/Button.vue'
import Modal from '@/components/ui/Modal.vue'
import type { SavedView } from '@/lib/api'
import { VIEW_KINDS, type ViewKind } from '@/lib/listViews'
import { viewIconComponent } from '@/lib/viewIcons'
import { t } from '@/i18n'

const props = defineProps<{
  open: boolean
  busy?: boolean
  /** Saved view templates that can be applied to this list. */
  templates?: SavedView[]
}>()
const emit = defineEmits<{
  close: []
  create: [name: string, kind: ViewKind, pinned: boolean]
  createFromTemplate: [templateId: string, name: string, pinned: boolean]
  removeTemplate: [templateId: string]
  /** Opens the dialog that saves the displayed view as a template. */
  saveCurrentAsTemplate: []
}>()

const TEMPLATE_PREFIX = 'template:'
const query = ref('')
/** Chosen view type, or `template:<id>` to start from a template. */
const kind = ref<string>('list')
const name = ref('')
const pinned = ref(true)
const nameTouched = ref(false)

const visibleKinds = computed(() => {
  const needle = query.value.trim().toLowerCase()
  return VIEW_KINDS.filter(
    (entry) =>
      !needle ||
      entry.label.toLowerCase().includes(needle) ||
      entry.description.toLowerCase().includes(needle),
  )
})
const visibleTemplates = computed(() => {
  const needle = query.value.trim().toLowerCase()
  return (props.templates ?? []).filter(
    (template) => !needle || template.name.toLowerCase().includes(needle),
  )
})
const templateOf = (value: string) =>
  value.startsWith(TEMPLATE_PREFIX)
    ? props.templates?.find((template) => template.id === value.slice(TEMPLATE_PREFIX.length))
    : undefined
const label = (value: string) =>
  templateOf(value)?.name ?? VIEW_KINDS.find((entry) => entry.kind === value)?.label ?? ''
const kindLabel = (template: SavedView) =>
  VIEW_KINDS.find((entry) => entry.kind === template.configuration?.kind)?.label ?? t('common.view')

watch(
  () => props.open,
  (open) => {
    if (!open) return
    query.value = ''
    kind.value = 'list'
    name.value = label('list')
    pinned.value = true
    nameTouched.value = false
  },
)
watch(kind, (value) => {
  if (!nameTouched.value) name.value = label(value)
})

// A deleted template does not stay selected.
watch(
  () => props.templates,
  () => {
    if (kind.value.startsWith(TEMPLATE_PREFIX) && !templateOf(kind.value)) kind.value = 'list'
  },
)

function submit() {
  const title = name.value.trim()
  if (!title) return
  const template = templateOf(kind.value)
  if (template) emit('createFromTemplate', template.id, title, pinned.value)
  else emit('create', title, kind.value as ViewKind, pinned.value)
}
</script>

<template>
  <Modal
    :open="open"
    :title="t('view.add.title')"
    :description="t('view.add.hint')"
    @close="emit('close')"
  >
    <form class="space-y-5" @submit.prevent="submit">
      <label class="relative block">
        <span class="sr-only">{{ t('view.add.search') }}</span>
        <Search class="absolute left-3 top-2.5 size-4 text-muted-foreground" aria-hidden="true" />
        <input
          v-model="query"
          type="search"
          :placeholder="t('view.add.search')"
          class="w-full rounded-md border bg-background py-2 pl-9 pr-3 text-sm"
        />
      </label>
      <div role="radiogroup" :aria-label="t('view.add.type')" class="grid gap-2 sm:grid-cols-2">
        <label
          v-for="entry in visibleKinds"
          :key="entry.kind"
          class="flex cursor-pointer items-start gap-3 rounded-lg border p-3 text-sm has-[:checked]:border-primary has-[:checked]:bg-accent"
        >
          <input v-model="kind" type="radio" name="view-kind" :value="entry.kind" class="sr-only" />
          <component
            :is="viewIconComponent(entry.kind, '')"
            class="mt-0.5 size-5 shrink-0"
            aria-hidden="true"
          />
          <span>
            <span class="block font-medium">{{ entry.label }}</span>
            <span class="text-muted-foreground">{{ entry.description }}</span>
          </span>
        </label>
        <p
          v-if="!visibleKinds.length && !visibleTemplates.length"
          class="text-sm text-muted-foreground sm:col-span-2"
        >
          {{ t('view.add.noType') }}
        </p>
      </div>
      <section class="grid gap-2" aria-labelledby="add-view-templates">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h3 id="add-view-templates" class="ds-overline text-fg-tertiary">
            {{ t('view.template.from') }}
          </h3>
          <Button variant="ghost" size="sm" :disabled="busy" @click="emit('saveCurrentAsTemplate')">
            <FileStack class="size-4" aria-hidden="true" />
            {{ t('view.template.saveCurrent') }}
          </Button>
        </div>
        <p v-if="!templates?.length" class="text-sm text-muted-foreground">
          {{ t('view.template.empty') }}
        </p>
        <p v-else-if="!visibleTemplates.length" class="text-sm text-muted-foreground">
          {{ t('view.template.noMatch') }}
        </p>
        <div
          v-else
          role="radiogroup"
          :aria-label="t('view.template.list')"
          class="grid gap-2 sm:grid-cols-2"
        >
          <div
            v-for="template in visibleTemplates"
            :key="template.id"
            class="flex items-start gap-1 rounded-lg border text-sm has-[:checked]:border-primary has-[:checked]:bg-accent"
          >
            <label class="flex min-w-0 flex-1 cursor-pointer items-start gap-3 p-3">
              <input
                v-model="kind"
                type="radio"
                name="view-kind"
                :value="`${TEMPLATE_PREFIX}${template.id}`"
                class="sr-only"
              />
              <FileStack class="mt-0.5 size-5 shrink-0" aria-hidden="true" />
              <span class="min-w-0">
                <span class="block truncate font-medium" :title="template.name">{{
                  template.name
                }}</span>
                <span class="text-muted-foreground">{{
                  t('view.template.kind', { kind: kindLabel(template) })
                }}</span>
              </span>
            </label>
            <button
              type="button"
              class="m-2 grid size-8 shrink-0 place-items-center rounded-md text-ic-secondary hover:bg-hover hover:text-destructive focus-visible:shadow-focus focus-visible:outline-none"
              :aria-label="t('view.template.delete', { name: template.name })"
              :disabled="busy"
              @click="emit('removeTemplate', template.id)"
            >
              <Trash2 class="size-4" aria-hidden="true" />
            </button>
          </div>
        </div>
      </section>
      <label class="grid gap-1 text-sm">
        {{ t('view.name') }}
        <input
          v-model="name"
          required
          maxlength="80"
          class="rounded-md border bg-background px-3 py-2"
          @input="nameTouched = true"
        />
      </label>
      <label class="flex items-center gap-2 text-sm">
        <input v-model="pinned" type="checkbox" />
        {{ t('view.pin') }}
      </label>
      <div class="flex justify-end gap-2">
        <Button variant="outline" @click="emit('close')">{{ t('common.cancel') }}</Button>
        <Button
          type="submit"
          :disabled="busy || !name.trim() || (!visibleKinds.length && !visibleTemplates.length)"
        >
          {{ busy ? t('common.adding') : t('view.add.submit') }}
        </Button>
      </div>
    </form>
  </Modal>
</template>
