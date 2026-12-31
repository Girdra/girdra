<script setup lang="ts">
import SelectField from '@/components/ds/SelectField.vue'
import { externalUrl, externalHost } from '@/lib/externalUrl'
import { computed, ref, watch } from 'vue'
import { ExternalLink, Link2, Plus, Trash2 } from '@lucide/vue'
import Button from '@/components/ui/Button.vue'
import {
  api,
  archiveItemLink,
  createItemLink,
  getOrganizationItem,
  listItemPullRequests,
  listItemLinks,
  updateItemLink,
} from '@/lib/api'
import type { ItemLink, ItemLinkKind, OrganizationItem, RelationChoice } from '@/lib/api'

const props = defineProps<{
  itemId: string
  listId: string
  disabled?: boolean
  parent?: OrganizationItem
  children: OrganizationItem[]
}>()
const emit = defineEmits<{ openItem: [item: OrganizationItem]; count: [count: number] }>()

const links = ref<ItemLink[]>([])
const choices = ref<RelationChoice[]>([])
const targetID = ref('')
const search = ref('')
const kind = ref<ItemLinkKind>('related')
const url = ref('')
const title = ref('')
const error = ref('')
const loading = ref(false)
const saving = ref(false)
const editing = ref<string | null>(null)
const editTitle = ref('')
const editURL = ref('')
const editRelationKind = ref<ItemLinkKind>('related')
const editTargetID = ref('')
const editDirection = ref<'outgoing' | 'incoming'>('outgoing')
const editingRelation = ref<string | null>(null)

const relationLinks = computed(() => links.value.filter((link) => link.kind !== 'web'))
const externalLinks = computed(() => links.value.filter((link) => link.kind === 'web'))
const applicationLinks = computed(() => externalLinks.value.filter((link) => githubLink(link.url)))
const webLinks = computed(() => externalLinks.value.filter((link) => !githubLink(link.url)))
const totalLinkCount = computed(
  () => links.value.length + Number(Boolean(props.parent)) + props.children.length,
)

function githubLink(raw?: string) {
  if (!raw) return false
  try {
    const url = new URL(raw)
    return (
      url.hostname === 'github.com' &&
      /^\/[^/]+\/[^/]+\/(?:pull\/\d+|issues\/\d+|commit\/[0-9a-f]{7,40})\/?$/.test(url.pathname)
    )
  } catch {
    return false
  }
}

function githubKind(raw?: string): ItemLink['applicationKind'] {
  if (!raw) return undefined
  if (/\/pull\/\d+\/?$/.test(raw)) return 'pull-request'
  if (/\/issues\/\d+\/?$/.test(raw)) return 'issue'
  if (/\/commit\/[0-9a-f]{7,40}\/?$/.test(raw)) return 'commit'
  return undefined
}

function githubStateLabel(state: string) {
  if (state.toLowerCase() === 'open') return 'Ouverte'
  if (state.toLowerCase() === 'closed') return 'Fermée'
  return state
}

async function load() {
  if (!props.itemId) return
  loading.value = true
  try {
    links.value = (await listItemLinks(props.itemId)) ?? []
    const [pullRequests, issueLinks] = await Promise.all([
      listItemPullRequests(props.itemId).catch(() => []),
      api
        .listOrganizationLists()
        .then((lists) => lists.find((list) => list.id === props.listId)?.spaceId)
        .then((workspaceId) => (workspaceId ? api.listGitHubIssueLinks(workspaceId) : []))
        .catch(() => []),
    ])
    links.value = links.value.map((link) => {
      const applicationKind = githubKind(link.url)
      const pullRequest =
        applicationKind === 'pull-request'
          ? pullRequests.find((request) => request.url === link.url)
          : undefined
      const issue =
        applicationKind === 'issue'
          ? issueLinks.find((candidate) => candidate.issueUrl === link.url)
          : undefined
      return {
        ...link,
        ...(applicationKind ? { application: 'github' as const, applicationKind } : {}),
        ...(pullRequest
          ? {
              applicationState: pullRequest.merged
                ? 'Fusionnée'
                : githubStateLabel(pullRequest.state),
            }
          : issue
            ? { applicationState: githubStateLabel(issue.state) }
            : {}),
      }
    })
    emit('count', totalLinkCount.value)
    error.value = ''
  } catch {
    error.value = 'Impossible de charger les liens.'
    emit('count', totalLinkCount.value)
  } finally {
    loading.value = false
  }
}

let searchTimer: ReturnType<typeof setTimeout> | undefined
watch(search, (value) => {
  if (searchTimer) clearTimeout(searchTimer)
  if (!value.trim()) {
    choices.value = []
    return
  }
  searchTimer = setTimeout(async () => {
    try {
      choices.value = ((await api.listRelationChoices('item', value.trim())) ?? []).filter(
        (choice) => choice.id !== props.itemId && choice.available && !choice.archived,
      )
    } catch {
      error.value = 'Impossible de rechercher les éléments.'
    }
  }, 200)
})
watch(() => props.itemId, load, { immediate: true })
watch(
  () => [props.parent?.id, props.children.map((child) => child.id).join(',')],
  () => emit('count', totalLinkCount.value),
)

async function addLink() {
  saving.value = true
  try {
    if (kind.value === 'web') {
      await createItemLink(props.itemId, { kind: 'web', url: url.value, title: title.value })
      url.value = ''
      title.value = ''
    } else {
      if (!targetID.value) {
        error.value = 'Choisissez un élément à relier.'
        return
      }
      await createItemLink(props.itemId, {
        kind: kind.value,
        targetItemId: targetID.value,
        inverse: kind.value === 'blocks' && direction.value === 'incoming',
      })
      targetID.value = ''
      search.value = ''
    }
    await load()
  } catch (cause) {
    error.value =
      cause instanceof Error ? cause.message : 'Impossible d’ajouter le lien. Vérifiez la cible.'
  } finally {
    saving.value = false
  }
}

const direction = ref<'outgoing' | 'incoming'>('outgoing')

async function removeLink(link: ItemLink) {
  try {
    await archiveItemLink(props.itemId, link)
    await load()
  } catch {
    error.value = 'Impossible de retirer le lien. Actualisez la liste et réessayez.'
  }
}

function beginEdit(link: ItemLink) {
  editing.value = link.id
  editTitle.value = link.title ?? ''
  editURL.value = link.url ?? ''
}

function beginEditRelation(link: ItemLink) {
  editingRelation.value = link.id
  editRelationKind.value = link.kind
  editTargetID.value = link.targetItemId ?? ''
  editDirection.value = link.inverse ? 'incoming' : 'outgoing'
}

async function saveRelation(link: ItemLink) {
  try {
    await updateItemLink(props.itemId, {
      ...link,
      kind: editRelationKind.value,
      targetItemId: editTargetID.value,
      inverse: editRelationKind.value === 'blocks' && editDirection.value === 'incoming',
    })
    editingRelation.value = null
    await load()
  } catch {
    error.value = 'Impossible de modifier la relation.'
  }
}

async function saveEdit(link: ItemLink) {
  try {
    await updateItemLink(props.itemId, { ...link, title: editTitle.value, url: editURL.value })
    editing.value = null
    await load()
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'Impossible de modifier le lien.'
  }
}

function label(link: ItemLink) {
  if (link.kind === 'related') return 'Lié à'
  if (link.kind === 'duplicate') return 'Doublon de'
  if (link.kind === 'blocks') return link.inverse ? 'Est bloqué par' : 'Bloque'
  return 'Lien web'
}

async function openTarget(link: ItemLink) {
  if (!link.target || link.target.archived) return
  try {
    emit('openItem', await getOrganizationItem(link.target.id))
  } catch {
    error.value = 'Impossible d’ouvrir cet élément.'
  }
}

function openHierarchyItem(item: OrganizationItem) {
  emit('openItem', item)
}
</script>

<template>
  <section aria-label="Liens" class="grid gap-4">
    <form class="grid gap-2 rounded-lg border border-line-subtle p-3" @submit.prevent="addLink">
      <label class="grid gap-1">
        <span class="ds-caption text-fg-secondary">Type de lien</span>
        <SelectField
          v-model="kind"
          aria-label="Type de lien"
          :options="[
            { value: 'related', label: 'Lié à' },
            { value: 'blocks', label: 'Dépendance' },
            { value: 'duplicate', label: 'Doublon de' },
            { value: 'web', label: 'Lien web ou application' },
          ]"
        />
      </label>
      <template v-if="kind === 'web'">
        <label class="grid gap-1">
          <span class="ds-caption text-fg-secondary">URL (http ou https)</span>
          <input
            v-model="url"
            type="url"
            required
            class="ds-body-sm h-9 rounded-md border border-line-input bg-background px-2"
          />
        </label>
        <label class="grid gap-1">
          <span class="ds-caption text-fg-secondary">Titre (facultatif)</span>
          <input
            v-model="title"
            class="ds-body-sm h-9 rounded-md border border-line-input bg-background px-2"
          />
        </label>
      </template>
      <template v-else>
        <label v-if="kind === 'blocks'" class="grid gap-1">
          <span class="ds-caption text-fg-secondary">Sens de la dépendance</span>
          <SelectField
            v-model="direction"
            aria-label="Sens de la dépendance"
            :options="[
              { value: 'outgoing', label: 'Cet élément bloque la cible' },
              { value: 'incoming', label: 'Cet élément est bloqué par la cible' },
            ]"
          />
        </label>
        <label class="grid gap-1">
          <span class="ds-caption text-fg-secondary">Rechercher par identifiant ou titre</span>
          <input
            v-model="search"
            class="ds-body-sm h-9 rounded-md border border-line-input bg-background px-2"
          />
        </label>
        <label class="grid gap-1">
          <span class="ds-caption text-fg-secondary">Élément cible</span>
          <SelectField
            v-model="targetID"
            aria-label="Élément cible"
            :options="[
              { value: '', label: 'Choisir un élément', disabled: true },
              ...choices.map((choice) => ({ value: choice.id, label: choice.label })),
            ]"
          />
        </label>
      </template>
      <p v-if="error" role="alert" class="ds-caption text-danger">{{ error }}</p>
      <Button type="submit" size="sm" class="justify-self-end" :disabled="disabled || saving">
        <Plus class="size-3.5" aria-hidden="true" />Ajouter le lien
      </Button>
    </form>

    <div v-if="loading" role="status" class="ds-caption text-fg-tertiary">
      Chargement des liens…
    </div>
    <section aria-label="Relations" class="grid gap-2">
      <h3 class="ds-heading">
        Relations <span class="ds-caption text-fg-tertiary">{{ relationLinks.length }}</span>
      </h3>
      <ul class="grid gap-2">
        <li v-if="parent" class="flex items-center gap-2 rounded-lg border border-line-subtle p-3">
          <Link2 class="size-4 shrink-0" aria-hidden="true" />
          <button class="min-w-0 flex-1 text-left" @click="openHierarchyItem(parent)">
            <span class="ds-caption block text-fg-tertiary">Sous-élément de</span>
            <span class="ds-body-sm block truncate"
              >{{ parent.publicId }} · {{ parent.title }}</span
            >
            <span class="ds-caption block text-fg-tertiary">{{ parent.status }}</span>
          </button>
        </li>
        <li
          v-for="child in children"
          :key="child.id"
          class="flex items-center gap-2 rounded-lg border border-line-subtle p-3"
        >
          <Link2 class="size-4 shrink-0" aria-hidden="true" />
          <button class="min-w-0 flex-1 text-left" @click="openHierarchyItem(child)">
            <span class="ds-caption block text-fg-tertiary">Sous-élément</span>
            <span class="ds-body-sm block truncate">{{ child.publicId }} · {{ child.title }}</span>
            <span class="ds-caption block text-fg-tertiary">{{ child.status }}</span>
          </button>
        </li>
        <li
          v-for="link in relationLinks"
          :key="link.id"
          class="flex items-center gap-2 rounded-lg border border-line-subtle p-3"
        >
          <Link2 class="size-4 shrink-0" aria-hidden="true" />
          <div v-if="editingRelation === link.id" class="grid min-w-0 flex-1 gap-2">
            <SelectField
              v-model="editRelationKind"
              aria-label="Type de relation"
              :options="[
                { value: 'related', label: 'Lié à' },
                { value: 'blocks', label: 'Dépendance' },
                { value: 'duplicate', label: 'Doublon de' },
              ]"
            />
            <input
              v-model="search"
              aria-label="Rechercher une nouvelle cible"
              placeholder="Rechercher une cible"
            />
            <SelectField
              v-model="editTargetID"
              aria-label="Nouvelle cible"
              :options="[
                { value: link.targetItemId, label: link.target?.title ?? link.targetItemId },
                ...choices
                  .filter((choice) => choice.id !== link.targetItemId)
                  .map((choice) => ({
                    value: choice.id,
                    label: choice.label,
                  })),
              ]"
            />
            <SelectField
              v-if="editRelationKind === 'blocks'"
              v-model="editDirection"
              aria-label="Sens de la dépendance"
              :options="[
                { value: 'outgoing', label: 'Cet élément bloque la cible' },
                { value: 'incoming', label: 'Cet élément est bloqué par la cible' },
              ]"
            />
            <div class="flex gap-2">
              <Button size="sm" :disabled="disabled" @click="saveRelation(link)">
                Enregistrer
              </Button>
              <Button size="sm" variant="ghost" @click="editingRelation = null">Annuler</Button>
            </div>
          </div>
          <button
            v-else
            class="min-w-0 flex-1 text-left"
            :disabled="!link.target || link.target.archived"
            @click="openTarget(link)"
          >
            <span class="ds-caption block text-fg-tertiary">{{ label(link) }}</span>
            <span class="ds-body-sm block truncate"
              >{{ link.target?.publicId ? `${link.target.publicId} · ` : ''
              }}{{ link.target?.title ?? 'Élément indisponible' }}</span
            >
            <span class="ds-caption block text-fg-tertiary">{{
              link.target?.archived ? 'Archivé' : link.target?.status
            }}</span>
          </button>
          <p v-if="link.createsCycle" role="status" class="ds-caption text-warning">
            Cycle de blocage
          </p>
          <Button
            v-if="editingRelation !== link.id"
            size="sm"
            variant="ghost"
            :disabled="disabled"
            @click="beginEditRelation(link)"
          >
            Modifier
          </Button>
          <Button
            size="sm"
            variant="ghost"
            :disabled="disabled"
            :aria-label="`Retirer ${label(link)}`"
            @click="removeLink(link)"
          >
            <Trash2 class="size-4" aria-hidden="true" />
          </Button>
        </li>
        <li v-if="!relationLinks.length" class="ds-caption text-fg-tertiary">Aucune relation.</li>
      </ul>
    </section>

    <section aria-label="Liens web et applications" class="grid gap-2">
      <h3 class="ds-heading">
        Applications <span class="ds-caption text-fg-tertiary">{{ applicationLinks.length }}</span>
      </h3>
      <ul class="grid gap-2">
        <li
          v-for="link in applicationLinks"
          :key="link.id"
          class="flex items-center gap-2 rounded-lg border border-line-subtle p-3"
        >
          <ExternalLink class="size-4 shrink-0" aria-hidden="true" />
          <template v-if="editing === link.id">
            <input v-model="editTitle" aria-label="Titre du lien" class="min-w-0 flex-1" />
            <input v-model="editURL" type="url" aria-label="URL du lien" class="min-w-0 flex-1" />
            <Button size="sm" variant="ghost" :disabled="disabled" @click="saveEdit(link)">
              Enregistrer
            </Button>
          </template>
          <template v-else>
            <span class="ds-caption text-fg-tertiary"
              >GitHub ·
              {{
                link.applicationKind === 'pull-request'
                  ? 'Pull Request'
                  : link.applicationKind === 'issue'
                    ? 'Issue'
                    : 'Commit'
              }}<template v-if="link.applicationState">
                · {{ link.applicationState }}</template
              ></span
            >
            <a
              :href="externalUrl(link.url)"
              target="_blank"
              rel="noopener noreferrer"
              class="ds-body-sm min-w-0 flex-1 truncate"
              >{{ link.title || link.url }}</a
            >
            <Button size="sm" variant="ghost" :disabled="disabled" @click="beginEdit(link)">
              Modifier
            </Button>
          </template>
          <Button
            size="sm"
            variant="ghost"
            :disabled="disabled"
            :aria-label="`Retirer le lien ${link.title || link.url}`"
            @click="removeLink(link)"
          >
            <Trash2 class="size-4" aria-hidden="true" />
          </Button>
        </li>
        <li v-if="!applicationLinks.length" class="ds-caption text-fg-tertiary">
          Aucune application liée.
        </li>
      </ul>
    </section>

    <section aria-label="Liens web" class="grid gap-2">
      <h3 class="ds-heading">
        Liens web <span class="ds-caption text-fg-tertiary">{{ webLinks.length }}</span>
      </h3>
      <ul class="grid gap-2">
        <li
          v-for="link in webLinks"
          :key="link.id"
          class="flex items-center gap-2 rounded-lg border border-line-subtle p-3"
        >
          <template v-if="editing === link.id">
            <input v-model="editTitle" aria-label="Titre du lien" class="min-w-0 flex-1" />
            <input v-model="editURL" aria-label="URL du lien" class="min-w-0 flex-1" />
            <Button size="sm" variant="ghost" :disabled="disabled" @click="saveEdit(link)">
              Enregistrer
            </Button>
          </template>
          <a
            v-else
            :href="externalUrl(link.url)"
            target="_blank"
            rel="noopener noreferrer"
            class="ds-body-sm min-w-0 flex-1 truncate"
          >
            {{ link.title || externalHost(link.url) }}
          </a>
          <span v-if="editing !== link.id" class="ds-caption text-fg-tertiary">
            {{ externalHost(link.url) }}
          </span>
          <Button
            v-if="editing !== link.id"
            size="sm"
            variant="ghost"
            :disabled="disabled"
            @click="beginEdit(link)"
          >
            Modifier
          </Button>
          <Button
            size="sm"
            variant="ghost"
            :disabled="disabled"
            :aria-label="`Retirer le lien ${link.title || link.url}`"
            @click="removeLink(link)"
          >
            <Trash2 class="size-4" aria-hidden="true" />
          </Button>
        </li>
        <li v-if="!webLinks.length" class="ds-caption text-fg-tertiary">Aucun lien externe.</li>
      </ul>
    </section>
  </section>
</template>
