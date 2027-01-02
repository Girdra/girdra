<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import MultiPicker, { type MultiPickerOption } from '@/components/ds/MultiPicker.vue'
import SelectField from '@/components/ds/SelectField.vue'
import Button from '@/components/ui/Button.vue'
import Modal from '@/components/ui/Modal.vue'
import { api, type SavedView } from '@/lib/api'
import { t } from '@/i18n'
import type { PortalPublication } from '@/types/api'

export type PortalNode = { kind: PortalPublication['kind']; id: string; name: string }

/**
 * Side panel of one publication setting. The types and the prefixes are picked among the ones that
 * exist: nothing picked means everything is published.
 */
const props = defineProps<{ nodes: PortalNode[]; publication?: PortalPublication }>()
const emit = defineEmits<{ close: []; saved: [] }>()

const kindLabel = (kind: PortalPublication['kind']) =>
  kind === 'space'
    ? t('publication.kind.space')
    : kind === 'folder'
      ? t('publication.kind.folder')
      : t('publication.kind.list')
const nodeKey = (node: { kind: string; id: string }) => `${node.kind}:${node.id}`

const editing = computed(() => Boolean(props.publication))
const draft = reactive({
  node: props.publication ? nodeKey(props.publication) : '',
  published: props.publication?.published ?? true,
  showDescription: props.publication?.showDescription ?? false,
  showClosed: props.publication?.showClosed ?? false,
  acceptRequests: props.publication?.acceptRequests ?? false,
  acceptComments: props.publication?.acceptComments ?? false,
  rulesUrl: props.publication?.rulesUrl ?? '',
  itemTypes: [...(props.publication?.itemTypes ?? [])],
  itemPrefixes: [...(props.publication?.itemPrefixes ?? [])],
  viewIds: [...(props.publication?.viewIds ?? [])],
})
const viewOptions = ref<MultiPickerOption[]>([])
const typeOptions = ref<MultiPickerOption[]>([])
const prefixOptions = ref<MultiPickerOption[]>([])
const busy = ref(false)
const error = ref('')

const nodeOptions = computed(() =>
  props.nodes.map((node) => ({
    value: nodeKey(node),
    label: `${kindLabel(node.kind)} · ${node.name}`,
  })),
)

onMounted(async () => {
  const [types, prefixes, views] = await Promise.allSettled([
    api.listTaskTypes(),
    api.listItemPrefixes(),
    api.listSavedViews(),
  ])
  if (views.status === 'fulfilled')
    viewOptions.value = views.value
      .filter((view) => !view.archivedAt && shareable(view))
      .map((view) => ({ value: view.id, label: `${view.name} · ${view.configuration?.kind}` }))
  if (types.status === 'fulfilled')
    typeOptions.value = types.value
      .filter((type) => !type.archivedAt)
      .map((type) => ({ value: type.name, label: type.name }))
  if (prefixes.status === 'fulfilled')
    prefixOptions.value = prefixes.value.map((prefix) => ({ value: prefix, label: prefix }))
})

/** Only the list, board and table views of one list can be shared. */
const SHAREABLE = ['list', 'board', 'table']
const shareable = (view: SavedView) =>
  SHAREABLE.includes(view.configuration?.kind ?? '') &&
  (view.configuration?.listIds.length ?? 0) <= 1

async function save() {
  const node = props.nodes.find((entry) => nodeKey(entry) === draft.node)
  if (!node || busy.value) return
  busy.value = true
  error.value = ''
  try {
    await api.savePortalPublication({
      kind: node.kind,
      id: node.id,
      published: draft.published,
      statusIds: props.publication?.statusIds ?? [],
      fieldIds: props.publication?.fieldIds ?? [],
      showDescription: draft.showDescription,
      showClosed: draft.showClosed,
      acceptRequests: draft.acceptRequests,
      acceptComments: draft.acceptComments,
      rulesUrl: draft.rulesUrl.trim(),
      itemTypes: draft.itemTypes,
      itemPrefixes: draft.itemPrefixes,
      viewIds: draft.viewIds,
    })
    emit('saved')
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : t('publication.saveFailed')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <Modal
    open
    placement="right"
    :title="editing ? t('publication.editTitle') : t('publication.newTitle')"
    :description="t('publication.editorHint')"
    @close="emit('close')"
  >
    <form class="grid gap-6" @submit.prevent="save">
      <section class="grid gap-2">
        <h3 class="ds-body-sm-strong">{{ t('publication.node') }}</h3>
        <SelectField
          v-model="draft.node"
          :options="nodeOptions"
          :disabled="editing || busy"
          :placeholder="t('publication.nodePlaceholder')"
          :aria-label="t('publication.node')"
          data-testid="publication-node"
        />
        <p class="ds-caption text-muted-foreground">{{ t('publication.nodeHint') }}</p>
      </section>
      <section class="grid gap-2">
        <label class="flex items-center gap-2 text-sm">
          <input v-model="draft.published" type="checkbox" />
          {{ t('publication.published') }}
        </label>
        <label class="flex items-center gap-2 text-sm">
          <input v-model="draft.showDescription" type="checkbox" />
          {{ t('publication.showDescription') }}
        </label>
        <label class="flex items-center gap-2 text-sm">
          <input v-model="draft.showClosed" type="checkbox" data-testid="publication-show-closed" />
          {{ t('publication.showClosed') }}
        </label>
        <label class="flex items-center gap-2 text-sm">
          <input
            v-model="draft.acceptRequests"
            type="checkbox"
            data-testid="publication-accept-requests"
          />
          {{ t('publication.acceptRequests') }}
        </label>
        <p class="ds-caption text-muted-foreground">{{ t('publication.acceptRequestsHint') }}</p>
        <label class="flex items-center gap-2 text-sm">
          <input
            v-model="draft.acceptComments"
            type="checkbox"
            data-testid="publication-accept-comments"
          />
          {{ t('publication.acceptComments') }}
        </label>
        <p class="ds-caption text-muted-foreground">{{ t('publication.acceptCommentsHint') }}</p>
        <label class="grid gap-1 text-sm">
          {{ t('publication.rulesUrl') }}
          <input
            v-model="draft.rulesUrl"
            type="url"
            maxlength="500"
            placeholder="https://"
            class="input"
            data-testid="publication-rules-url"
          />
        </label>
        <p class="ds-caption text-muted-foreground">{{ t('publication.rulesUrlHint') }}</p>
      </section>
      <MultiPicker
        v-model="draft.itemTypes"
        :label="t('publication.typesLabel')"
        :options="typeOptions"
        :empty-hint="t('publication.allTypes')"
        :no-options="t('publication.noTypes')"
      />
      <MultiPicker
        v-model="draft.itemPrefixes"
        :label="t('publication.prefixesLabel')"
        :options="prefixOptions"
        :empty-hint="t('publication.allPrefixes')"
        :no-options="t('publication.noPrefixes')"
      />
      <MultiPicker
        v-model="draft.viewIds"
        :label="t('publication.viewsLabel')"
        :options="viewOptions"
        :empty-hint="t('publication.noSharedViews')"
        :no-options="t('publication.noViews')"
      />
      <p class="ds-caption text-muted-foreground">{{ t('publication.viewsHint') }}</p>
      <InlineAlert v-if="error" variant="error">{{ error }}</InlineAlert>
      <div class="flex flex-wrap justify-end gap-2">
        <Button type="button" variant="outline" @click="emit('close')">{{
          t('common.cancel')
        }}</Button>
        <Button type="submit" :disabled="busy || !draft.node">{{ t('publication.add') }}</Button>
      </div>
    </form>
  </Modal>
</template>
