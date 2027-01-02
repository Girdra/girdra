<script setup lang="ts">
import { onMounted, ref } from 'vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import Button from '@/components/ui/Button.vue'
import Card from '@/components/ui/Card.vue'
import PortalPublicationEditor, {
  type PortalNode,
} from '@/components/views/settings/PortalPublicationEditor.vue'
import { api } from '@/lib/api'
import { t } from '@/i18n'
import type { PortalHost, PortalPublication } from '@/types/api'

/** Publication settings of the public portal: which space, folder or list visitors can read. */
type Node = PortalNode
const publications = ref<PortalPublication[]>([])
const nodes = ref<Node[]>([])
const hosts = ref<PortalHost[]>([])
const newHost = ref('')
const error = ref('')
const busy = ref(false)
/** The setting open in the side panel: `undefined` for a new one, `null` when closed. */
const editing = ref<PortalPublication | undefined | null>(null)

const nameOf = (publication: PortalPublication) =>
  nodes.value.find((node) => node.kind === publication.kind && node.id === publication.id)?.name ??
  publication.id
const kindLabel = (kind: PortalPublication['kind']) =>
  kind === 'space'
    ? t('publication.kind.space')
    : kind === 'folder'
      ? t('publication.kind.folder')
      : t('publication.kind.list')
const typesSummary = (publication: PortalPublication) =>
  publication.itemTypes.length
    ? t('publication.summaryTypes', { count: publication.itemTypes.length })
    : t('publication.allTypes')
const prefixesSummary = (publication: PortalPublication) =>
  publication.itemPrefixes.length
    ? publication.itemPrefixes.join(', ')
    : t('publication.allPrefixes')

async function load() {
  try {
    const [spaces, folders, lists, saved, savedHosts] = await Promise.all([
      api.listOrganizationSpaces(),
      api.listOrganizationFolders(),
      api.listOrganizationLists(),
      api.portalPublications(),
      api.portalHosts(),
    ])
    nodes.value = [
      ...spaces.map((space) => ({ kind: 'space' as const, id: space.id, name: space.name })),
      ...folders.map((folder) => ({ kind: 'folder' as const, id: folder.id, name: folder.name })),
      ...lists.map((list) => ({ kind: 'list' as const, id: list.id, name: list.name })),
    ]
    publications.value = saved
    hosts.value = savedHosts
  } catch {
    error.value = t('publication.loadFailed')
  }
}

async function saved() {
  editing.value = null
  try {
    publications.value = await api.portalPublications()
  } catch {
    error.value = t('publication.loadFailed')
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

async function addHost() {
  const name = newHost.value.trim()
  if (!name || busy.value) return
  busy.value = true
  error.value = ''
  try {
    await api.addPortalHost(name)
    hosts.value = await api.portalHosts()
    newHost.value = ''
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : t('portalHosts.failed')
  } finally {
    busy.value = false
  }
}

async function removeHost(host: PortalHost) {
  error.value = ''
  try {
    await api.deletePortalHost(host.name)
    hosts.value = hosts.value.filter((entry) => entry.name !== host.name)
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : t('portalHosts.failed')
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
        class="flex flex-wrap items-center justify-between gap-3 p-3 text-sm"
      >
        <span class="grid min-w-0 gap-0.5">
          <span class="truncate">
            {{ kindLabel(publication.kind) }} · {{ nameOf(publication) }} —
            {{ publication.published ? t('publication.published') : t('publication.hidden') }}
          </span>
          <span class="ds-caption text-muted-foreground">
            {{ typesSummary(publication) }} · {{ prefixesSummary(publication) }}
          </span>
        </span>
        <span class="flex gap-1">
          <Button
            type="button"
            size="sm"
            variant="outline"
            :aria-label="t('publication.editNamed', { name: nameOf(publication) })"
            @click="editing = publication"
          >
            {{ t('publication.edit') }}
          </Button>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            :aria-label="t('publication.removeNamed', { name: nameOf(publication) })"
            @click="remove(publication)"
          >
            {{ t('publication.remove') }}
          </Button>
        </span>
      </li>
    </ul>
    <p v-else class="text-sm text-muted-foreground">{{ t('publication.empty') }}</p>
    <Button
      type="button"
      variant="outline"
      class="w-full sm:w-auto sm:justify-self-start"
      :disabled="!nodes.length"
      data-testid="publication-new"
      @click="editing = undefined"
    >
      {{ t('publication.new') }}
    </Button>
    <div class="grid gap-3 border-t pt-4" data-testid="portal-hosts">
      <div>
        <h3 class="font-medium">{{ t('portalHosts.title') }}</h3>
        <p class="text-sm text-muted-foreground">{{ t('portalHosts.hint') }}</p>
      </div>
      <ul v-if="hosts.length" class="divide-y rounded-lg border">
        <li
          v-for="host in hosts"
          :key="host.name"
          class="flex items-center justify-between gap-3 p-3 text-sm"
        >
          <span>{{ host.name }}</span>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            :aria-label="t('portalHosts.removeNamed', { name: host.name })"
            @click="removeHost(host)"
          >
            {{ t('portalHosts.remove') }}
          </Button>
        </li>
      </ul>
      <p v-else class="text-sm text-muted-foreground">{{ t('portalHosts.empty') }}</p>
      <div class="flex flex-wrap gap-2">
        <input
          v-model="newHost"
          class="input min-w-0 flex-1 basis-56"
          :aria-label="t('portalHosts.name')"
          :placeholder="t('portalHosts.placeholder')"
          @keydown.enter.prevent="addHost"
        />
        <Button type="button" :disabled="busy || !newHost.trim()" @click="addHost">
          {{ t('portalHosts.add') }}
        </Button>
      </div>
    </div>
    <InlineAlert v-if="error" variant="error">{{ error }}</InlineAlert>
    <PortalPublicationEditor
      v-if="editing !== null"
      :nodes="nodes"
      :publication="editing"
      @close="editing = null"
      @saved="saved"
    />
  </Card>
</template>
