<script setup lang="ts">
import SelectField from '@/components/ds/SelectField.vue'
import { computed, nextTick, ref, watch } from 'vue'
import Button from '@/components/ui/Button.vue'
import Modal from '@/components/ui/Modal.vue'
import {
  HIERARCHY_COLORS,
  HIERARCHY_ICONS,
  hierarchyColor,
  type HierarchyKind,
} from '@/lib/hierarchyStyle'
import type { ItemOpenMode } from '@/lib/api'
import { MAX_SLUG_LENGTH, proposeSlug, slugError, uniqueSlug } from '@/lib/slug'
import { t } from '@/i18n'

export type HierarchyDetails = {
  name: string
  description: string
  icon: string
  color: string
  itemOpenMode?: ItemOpenMode
  /** Readable segment of the address; when empty, the address uses the id. */
  slug: string
}

const props = defineProps<{
  open: boolean
  mode: 'create' | 'edit'
  kind: HierarchyKind
  initial?: Partial<HierarchyDetails>
  /** Where the new node will live, shown under the title (“In Home”). */
  context?: string
  busy?: boolean
  /** Slugs and ids already used at this level (siblings of the node). */
  takenSlugs?: string[]
  /** Start of the address of the node, shown before the slug (“/spaces/home/”). */
  addressPrefix?: string
}>()
const emit = defineEmits<{ close: []; submit: [details: HierarchyDetails] }>()

const nameInput = ref<HTMLInputElement | null>(null)
const name = ref('')
const description = ref('')
const icon = ref('')
const color = ref('')
const itemOpenMode = ref<ItemOpenMode>('panel')
const slug = ref('')
/** On creation, the slug follows the name as long as the person has not edited it. */
const slugTouched = ref(false)
const proposal = computed(() => uniqueSlug(proposeSlug(name.value), props.takenSlugs ?? []))
const slugProblem = computed(() => {
  const value = slug.value.trim()
  if (!value) return ''
  return (
    slugError(value) || ((props.takenSlugs ?? []).includes(value) ? t('hierarchy.slugTaken') : '')
  )
})
watch(proposal, (value) => {
  if (props.mode === 'create' && !slugTouched.value) slug.value = value
})
function useProposal() {
  slug.value = proposal.value
  slugTouched.value = true
}

const titles: Record<HierarchyKind, { create: string; edit: string }> = {
  space: { create: t('hierarchy.space.new'), edit: t('hierarchy.space.edit') },
  folder: { create: t('hierarchy.folder.new'), edit: t('hierarchy.folder.edit') },
  list: { create: t('hierarchy.list.new'), edit: t('hierarchy.list.edit') },
}
const nameLabels: Record<HierarchyKind, string> = {
  space: t('hierarchy.space.name'),
  folder: t('hierarchy.folder.name'),
  list: t('hierarchy.list.name'),
}
const title = computed(() => titles[props.kind][props.mode])
const hasDescription = computed(() => props.kind !== 'folder')
const trimmed = computed(() => name.value.trim())

watch(
  () => props.open,
  (open) => {
    if (!open) return
    name.value = props.initial?.name ?? ''
    description.value = props.initial?.description ?? ''
    icon.value = props.initial?.icon ?? ''
    color.value = props.initial?.color ?? ''
    itemOpenMode.value = props.initial?.itemOpenMode ?? 'panel'
    slugTouched.value = false
    slug.value = props.mode === 'create' ? proposal.value : (props.initial?.slug ?? '')
    void nextTick(() => nameInput.value?.focus())
  },
  { immediate: true },
)

function submit() {
  if (!trimmed.value || slugProblem.value) return
  emit('submit', {
    name: trimmed.value,
    description: hasDescription.value ? description.value.trim() : '',
    icon: icon.value,
    color: color.value,
    slug: slug.value.trim(),
    ...(props.kind === 'space' ? { itemOpenMode: itemOpenMode.value } : {}),
  })
}
</script>

<template>
  <Modal :open="open" :title="title" :description="context" @close="emit('close')">
    <form class="space-y-5" @submit.prevent="submit">
      <label class="grid gap-1 text-sm">
        {{ nameLabels[kind] }}
        <input
          ref="nameInput"
          v-model="name"
          required
          maxlength="80"
          class="rounded-md border bg-background px-3 py-2"
          :placeholder="
            kind === 'space'
              ? t('hierarchy.space.placeholder')
              : kind === 'folder'
                ? t('hierarchy.folder.placeholder')
                : t('hierarchy.list.placeholder')
          "
        />
      </label>
      <div class="grid gap-1 text-sm">
        <label for="hierarchy-slug">{{ t('hierarchy.slug') }}</label>
        <div
          class="flex items-center rounded-md border bg-background focus-within:ring-2 focus-within:ring-ring"
        >
          <span
            v-if="addressPrefix"
            class="max-w-[50%] truncate pl-3 text-muted-foreground"
            :title="addressPrefix"
            >{{ addressPrefix }}</span
          >
          <input
            id="hierarchy-slug"
            v-model="slug"
            :maxlength="MAX_SLUG_LENGTH"
            class="min-w-0 flex-1 rounded-md bg-transparent px-3 py-2 outline-none"
            :class="{ 'pl-0.5': addressPrefix }"
            :placeholder="t('hierarchy.slugPlaceholder')"
            autocapitalize="off"
            spellcheck="false"
            :aria-invalid="Boolean(slugProblem)"
            aria-describedby="hierarchy-slug-hint"
            @input="slugTouched = true"
          />
        </div>
        <p
          id="hierarchy-slug-hint"
          class="text-xs"
          :class="slugProblem ? 'text-destructive' : 'text-muted-foreground'"
        >
          <template v-if="slugProblem">{{ slugProblem }}</template>
          <template v-else-if="!slug.trim()">{{ t('hierarchy.slugEmpty') }}</template>
          <template v-else>{{ t('hierarchy.slugHint') }}</template>
          <button
            v-if="proposal && proposal !== slug.trim()"
            type="button"
            class="ml-1 underline underline-offset-2 hover:text-foreground"
            @click="useProposal"
          >
            {{ t('hierarchy.slugSuggest', { slug: proposal }) }}
          </button>
        </p>
      </div>
      <label v-if="hasDescription" class="grid gap-1 text-sm">
        {{ t('hierarchy.description') }}
        <textarea
          v-model="description"
          rows="2"
          maxlength="500"
          class="rounded-md border bg-background px-3 py-2"
        />
      </label>
      <fieldset class="space-y-2">
        <legend class="text-sm">{{ t('common.icon') }}</legend>
        <div class="flex flex-wrap gap-1.5" role="radiogroup" :aria-label="t('common.icon')">
          <label
            class="grid h-9 cursor-pointer place-items-center rounded-md border px-2.5 text-xs has-[:checked]:border-primary has-[:checked]:bg-accent has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-ring"
          >
            <input v-model="icon" type="radio" name="hierarchy-icon" value="" class="sr-only" />
            {{ t('common.default') }}
          </label>
          <label
            v-for="entry in HIERARCHY_ICONS"
            :key="entry.name"
            :title="entry.label"
            class="grid size-9 cursor-pointer place-items-center rounded-md border has-[:checked]:border-primary has-[:checked]:bg-accent has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-ring"
          >
            <input
              v-model="icon"
              type="radio"
              name="hierarchy-icon"
              :value="entry.name"
              :aria-label="entry.label"
              class="sr-only"
            />
            <component :is="entry.component" class="size-4" aria-hidden="true" />
          </label>
        </div>
      </fieldset>
      <fieldset class="space-y-2">
        <legend class="text-sm">{{ t('common.color') }}</legend>
        <div class="flex flex-wrap gap-1.5" role="radiogroup" :aria-label="t('common.color')">
          <label
            class="grid h-8 cursor-pointer place-items-center rounded-md border px-2.5 text-xs has-[:checked]:border-primary has-[:checked]:bg-accent has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-ring"
          >
            <input v-model="color" type="radio" name="hierarchy-color" value="" class="sr-only" />
            {{ t('common.noneOption') }}
          </label>
          <label
            v-for="entry in HIERARCHY_COLORS"
            :key="entry.name"
            :title="entry.label"
            class="grid size-8 cursor-pointer place-items-center rounded-md border has-[:checked]:ring-2 has-[:checked]:ring-primary has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-ring"
          >
            <input
              v-model="color"
              type="radio"
              name="hierarchy-color"
              :value="entry.name"
              :aria-label="entry.label"
              class="sr-only"
            />
            <span
              class="size-4 rounded-full"
              :style="{ backgroundColor: hierarchyColor(entry.name) }"
              aria-hidden="true"
            />
          </label>
        </div>
      </fieldset>
      <label v-if="kind === 'space'" class="grid gap-1 text-sm">
        {{ t('hierarchy.openMode') }}
        <SelectField
          v-model="itemOpenMode"
          class="rounded-md border bg-background px-3 py-2"
          :options="[
            { value: 'panel', label: t('hierarchy.openMode.panel') },
            { value: 'modal', label: t('hierarchy.openMode.modal') },
            { value: 'fullscreen', label: t('hierarchy.openMode.fullscreen') },
          ]"
        />
      </label>
      <div class="flex justify-end gap-2">
        <Button variant="outline" @click="emit('close')">{{ t('common.cancel') }}</Button>
        <Button type="submit" :disabled="busy || !trimmed || Boolean(slugProblem)">
          {{
            busy ? t('common.saving') : mode === 'create' ? t('common.create') : t('common.save')
          }}
        </Button>
      </div>
    </form>
  </Modal>
</template>
