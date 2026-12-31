<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ArchiveRestore } from '@lucide/vue'
import Button from '@/components/ui/Button.vue'
import InlineAlert from '@/components/ds/InlineAlert.vue'
import EmptyState from '@/components/ui/EmptyState.vue'
import { useLiveRefresh } from '@/composables/useLiveUpdates'
import { useToast } from '@/composables/useToast'
import {
  api,
  type OrganizationFolder,
  type OrganizationItem,
  type OrganizationList,
  type OrganizationSpace,
} from '@/lib/api'

type Kind = 'items' | 'lists' | 'folders' | 'spaces'
const toast = useToast()
const kind = ref<Kind>('items')
const lists = ref<OrganizationList[]>([])
const folders = ref<OrganizationFolder[]>([])
const spaces = ref<OrganizationSpace[]>([])
const items = ref<OrganizationItem[]>([])
const loading = ref(false)
const error = ref('')
const restoring = ref('')

const labels: Record<Kind, string> = {
  items: 'Éléments',
  lists: 'Listes',
  folders: 'Dossiers',
  spaces: 'Espaces',
}

function changeKind(value: Kind) {
  kind.value = value
  void load()
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    if (kind.value === 'items') {
      const [activeLists, archivedLists] = await Promise.all([
        api.listOrganizationLists(),
        api.listArchivedOrganizationLists(),
      ])
      lists.value = [...activeLists, ...archivedLists]
      const results = await Promise.all(
        lists.value.map((list) => api.listOrganizationItems(list.id, true)),
      )
      items.value = results.flat()
    } else if (kind.value === 'lists') {
      lists.value = await api.listArchivedOrganizationLists()
    } else if (kind.value === 'folders') {
      folders.value = await api.listOrganizationFolders(true)
    } else {
      spaces.value = await api.listOrganizationSpaces(true)
    }
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'Le chargement a échoué.'
  } finally {
    loading.value = false
  }
}

async function restore(
  entry: OrganizationItem | OrganizationList | OrganizationFolder | OrganizationSpace,
) {
  restoring.value = entry.id
  try {
    if ('title' in entry) await api.restoreOrganizationItem(entry)
    else if ('commands' in entry) await api.restoreOrganizationList(entry)
    else if ('spaceId' in entry) await api.restoreOrganizationFolder(entry)
    else await api.restoreOrganizationSpace(entry)
    toast.success('Élément restauré.')
    await load()
  } catch (cause) {
    toast.error(cause instanceof Error ? cause.message : 'La restauration a échoué.')
  } finally {
    restoring.value = ''
  }
}

useLiveRefresh(() => void load())
onMounted(load)
</script>

<template>
  <div class="mx-auto w-full max-w-6xl space-y-5 p-3 sm:p-4">
    <header>
      <h2 class="ds-title-md">Éléments archivés</h2>
      <p class="ds-body-sm text-fg-secondary">
        Consultez les archives et restaurez les éléments ou listes nécessaires.
      </p>
    </header>
    <div
      class="grid grid-cols-2 gap-2 sm:flex sm:flex-wrap"
      role="group"
      aria-label="Type d’éléments archivés"
    >
      <Button
        v-for="(label, value) in labels"
        :key="value"
        :variant="kind === value ? 'default' : 'outline'"
        :aria-pressed="kind === value"
        @click="changeKind(value)"
        >{{ label }}</Button
      >
    </div>
    <p v-if="loading" role="status">
      Chargement des {{ labels[kind].toLocaleLowerCase('fr-FR') }} archivés…
    </p>
    <InlineAlert v-else-if="error" variant="error" title="Chargement impossible">
      {{ error }} <Button size="sm" variant="outline" @click="load">Réessayer</Button>
    </InlineAlert>
    <EmptyState
      v-else-if="
        !(kind === 'items'
          ? items.length
          : kind === 'lists'
            ? lists.length
            : kind === 'folders'
              ? folders.length
              : spaces.length)
      "
      title="Aucun élément archivé"
      :description="`Aucun ${labels[kind].toLocaleLowerCase('fr-FR')} archivé à afficher.`"
    />
    <ul v-else class="space-y-2" :aria-label="`${labels[kind]} archivés`">
      <li
        v-for="entry in kind === 'items'
          ? items
          : kind === 'lists'
            ? lists
            : kind === 'folders'
              ? folders
              : spaces"
        :key="entry.id"
        class="flex flex-col items-stretch gap-3 rounded-xl border border-line-subtle bg-surface p-3 sm:flex-row sm:items-center sm:justify-between"
      >
        <div class="min-w-0">
          <p class="break-words font-medium">{{ 'title' in entry ? entry.title : entry.name }}</p>
          <p class="ds-caption text-fg-tertiary">Version {{ entry.version }}</p>
        </div>
        <Button
          variant="outline"
          class="min-h-11 shrink-0 sm:min-h-9"
          :disabled="restoring === entry.id"
          :aria-label="`Restaurer ${'title' in entry ? entry.title : entry.name}`"
          @click="restore(entry)"
        >
          <ArchiveRestore class="size-4" aria-hidden="true" />
          {{ restoring === entry.id ? 'Restauration…' : 'Restaurer' }}
        </Button>
      </li>
    </ul>
  </div>
</template>
