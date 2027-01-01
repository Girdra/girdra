<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import { api } from '@/lib/api'
import { t } from '@/i18n'
import type { PortalPublication } from '@/types/api'

/** Publication settings of the public portal: which space, folder or list visitors can read. */
type Node = { kind: PortalPublication['kind']; id: string; name: string }
const publications = ref<PortalPublication[]>([])
const nodes = ref<Node[]>([])
const error = ref('')
const busy = ref(false)
const form = reactive({
  node: '',
  published: true,
  showDescription: false,
  itemTypes: '',
})

const nameOf = (publication: PortalPublication) =>
  nodes.value.find((node) => node.kind === publication.kind && node.id === publication.id)?.name ??
  publication.id
const kindLabel = (kind: PortalPublication['kind']) =>
  kind === 'space'
    ? t('publication.kind.space')
    : kind === 'folder'
      ? t('publication.kind.folder')
      : t('publication.kind.list')
const nodeKey = (node: Node) => `${node.kind}:${node.id}`
const options = computed(() =>
  nodes.value.map((node) => ({
    value: nodeKey(node),
    label: `${kindLabel(node.kind)} · ${node.name}`,
  })),
)

async function load() {
  try {
    const [spaces, folders, lists, saved] = await Promise.all([
      api.listOrganizationSpaces(),
      api.listOrganizationFolders(),
      api.listOrganizationLists(),
      api.portalPublications(),
    ])
    nodes.value = [
      ...spaces.map((space) => ({ kind: 'space' as const, id: space.id, name: space.name })),
      ...folders.map((folder) => ({ kind: 'folder' as const, id: folder.id, name: folder.name })),
      ...lists.map((list) => ({ kind: 'list' as const, id: list.id, name: list.name })),
    ]
    publications.value = saved
  } catch {
    error.value = t('publication.loadFailed')
  }
}

async function save() {
  const node = nodes.value.find((entry) => nodeKey(entry) === form.node)
  if (!node || busy.value) return
  busy.value = true
  error.value = ''
  try {
    await api.savePortalPublication({
      kind: node.kind,
      id: node.id,
      published: form.published,
      statusIds: [],
      fieldIds: [],
      showDescription: form.showDescription,
      itemTypes: form.itemTypes
        .split(',')
        .map((value) => value.trim())
        .filter(Boolean),
    })
    publications.value = await api.portalPublications()
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : t('publication.saveFailed')
  } finally {
    busy.value = false
  }
}

async function remove(publication: PortalPublication) {
  error.value = ''
  try {
    await api.deletePortalPublication(publication.kind, publication.id)
    publications.value = publications.value.filter(
      (entry) => !(entry.kind === publication.kind && entry.id === publication.id),
    )
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : t('publication.saveFailed')
  }
}

onMounted(load)
</script>

<template>
  <Card class="grid min-w-0 gap-4 p-4 sm:p-6" data-testid="portal-publication-card">
    <div>
      <h2 class="font-semibold">{{ t('publication.title') }}</h2>
      <p class="text-sm text-muted-foreground">{{ t('publication.hint') }}</p>
      <a href="/portal" class="text-sm underline" target="_blank" rel="noopener">{{
        t('publication.open')
      }}</a>
    </div>
    <ul v-if="publications.length" class="divide-y rounded-lg border" data-testid="publications">
      <li
        v-for="publication in publications"
        :key="`${publication.kind}:${publication.id}`"
        class="flex items-center justify-between gap-3 p-3 text-sm"
      >
        <span>
          {{ kindLabel(publication.kind) }} · {{ nameOf(publication) }} —
          {{ publication.published ? t('publication.published') : t('publication.hidden') }}
        </span>
        <Button
          type="button"
          size="sm"
          variant="ghost"
          :aria-label="t('publication.removeNamed', { name: nameOf(publication) })"
          @click="remove(publication)"
        >
          {{ t('publication.remove') }}
        </Button>
      </li>
    </ul>
    <p v-else class="text-sm text-muted-foreground">{{ t('publication.empty') }}</p>

    <div class="grid gap-3 sm:grid-cols-2">
      <label class="grid gap-1 text-sm">
        {{ t('publication.node') }}
        <select v-model="form.node" class="input" data-testid="publication-node">
          <option value="" disabled></option>
          <option v-for="option in options" :key="option.value" :value="option.value">
            {{ option.label }}
          </option>
        </select>
      </label>
      <label class="grid gap-1 text-sm">
        {{ t('publication.types') }}
        <input v-model="form.itemTypes" class="input" />
      </label>
      <label class="flex items-center gap-2 text-sm">
        <input v-model="form.published" type="checkbox" />
        {{ t('publication.published') }}
      </label>
      <label class="flex items-center gap-2 text-sm">
        <input v-model="form.showDescription" type="checkbox" />
        {{ t('publication.showDescription') }}
      </label>
    </div>
    <Button
      type="button"
      class="w-full sm:w-auto sm:justify-self-start"
      :disabled="busy || !form.node"
      @click="save"
    >
      {{ t('publication.add') }}
    </Button>
    <InlineAlert v-if="error" variant="error">{{ error }}</InlineAlert>
  </Card>
</template>
