<script setup lang="ts">
import { computed, ref, watch } from 'vue'

import SelectField from '@/components/ds/SelectField.vue'
import StatusPill from '@/components/ds/StatusPill.vue'
import Button from '@/components/ui/Button.vue'
import Input from '@/components/ui/Input.vue'
import Modal from '@/components/ui/Modal.vue'
import { Checkbox } from '@/components/ui/checkbox'
import { ApiError, api } from '@/lib/api'
import { describeWorkflowRule } from '@/lib/githubRepositories'
import type {
  GitHubListChoice,
  GitHubListMapping,
  GitHubListMappings,
  GitHubWorkflowStatusRule,
} from '@/types/api'

/** Liste et automatismes d'un seul dépôt : l'enregistrement ne touche pas aux autres dépôts. */
const props = defineProps<{
  connectorId: string
  version: number
  mapping: GitHubListMapping
  lists: GitHubListChoice[]
}>()
const emit = defineEmits<{
  close: []
  saved: [value: GitHubListMappings]
  'list-created': []
  reload: []
}>()

type Draft = {
  listId: string
  open: string
  closed: string
  rules: GitHubWorkflowStatusRule[]
}

const stored = (): Draft => ({
  listId: props.mapping.listId ?? '',
  open: props.mapping.openStatusId ?? '',
  closed: props.mapping.closedStatusId ?? '',
  rules: props.mapping.workflowRules.map((rule) => ({
    ...rule,
    workflowIds: [...rule.workflowIds],
    sourceStatusIds: [...rule.sourceStatusIds],
  })),
})

const draft = ref<Draft>(stored())
const saving = ref(false)
const error = ref('')
const creating = ref(false)
const newListName = ref('')
let created = false

const repository = computed(() => props.mapping.repository)
const list = computed(() => props.lists.find((entry) => entry.id === draft.value.listId))
const dirty = computed(() => JSON.stringify(draft.value) !== JSON.stringify(stored()))
const listChanged = computed(() => draft.value.listId !== (props.mapping.listId ?? ''))
const activeWorkflows = computed(() =>
  props.mapping.workflows.filter((workflow) => workflow.state === 'active'),
)
const listOptions = computed(() => [
  { value: '', label: 'Aucune liste' },
  ...props.lists.map((entry) => ({ value: entry.id, label: entry.name })),
])
const statusOptions = computed(() =>
  (list.value?.statuses ?? []).map((status) => ({ value: status.id, label: status.name })),
)

// Une liste créée depuis le panneau est déjà reliée par le serveur : le brouillon repart d'elle.
watch(
  () => props.mapping.listId,
  () => {
    if (!created) return
    created = false
    draft.value = stored()
  },
)

function defaultStatuses(value: GitHubListChoice | undefined) {
  const statuses = value?.statuses ?? []
  const open = statuses.find((status) => status.group === 'active') ?? statuses[0]
  const closed =
    statuses.find((status) => status.group === 'done') ??
    statuses.find((status) => status.group === 'closed') ??
    statuses.at(-1)
  return { open: open?.id ?? '', closed: closed?.id ?? '' }
}

/** Revenir à la liste enregistrée rend ses statuts et ses règles. */
function changeList(listId: string) {
  draft.value =
    listId === (props.mapping.listId ?? '')
      ? stored()
      : { listId, ...defaultStatuses(props.lists.find((entry) => entry.id === listId)), rules: [] }
}

function addRule() {
  const statuses = list.value?.statuses ?? []
  const targetStatusId = list.value?.pullRequestClosingStatusId ?? ''
  const targetIndex = statuses.findIndex((status) => status.id === targetStatusId)
  draft.value.rules.push({
    workflowIds: [],
    branch: '',
    sourceStatusIds: statuses
      .slice(0, Math.max(targetIndex, 0))
      .filter((status) => status.group === 'active')
      .map((status) => status.id),
    targetStatusId,
  })
}

/** Choix proposés, plus ceux déjà enregistrés qui n'existent plus : on peut ainsi les retirer. */
function workflowChoices(rule: GitHubWorkflowStatusRule) {
  const missing = rule.workflowIds.filter(
    (id) => !activeWorkflows.value.some((workflow) => workflow.id === id),
  )
  return [
    ...activeWorkflows.value.map(({ id, name }) => ({ id, name })),
    ...missing.map((id) => {
      const known = props.mapping.workflows.find((workflow) => workflow.id === id)
      return {
        id,
        name: known ? `${known.name} (désactivé)` : `Workflow supprimé (n° ${id})`,
      }
    }),
  ]
}

function sourceChoices(rule: GitHubWorkflowStatusRule) {
  const statuses = list.value?.statuses ?? []
  return [
    ...statuses.map(({ id, name }) => ({ id, name })),
    ...rule.sourceStatusIds
      .filter((id) => !statuses.some((status) => status.id === id))
      .map((id) => ({ id, name: 'Statut supprimé' })),
  ]
}

/** Le champ disparaît à la reprise : la règle redevient identique à celle enregistrée. */
function togglePause(rule: GitHubWorkflowStatusRule) {
  if (rule.paused) delete rule.paused
  else rule.paused = true
}

function toggled<T>(values: T[], value: T, checked: boolean): T[] {
  return checked ? [...new Set([...values, value])] : values.filter((entry) => entry !== value)
}

function fail(cause: unknown, fallback: string) {
  if (cause instanceof ApiError && cause.status === 409) {
    error.value =
      'Le connecteur a été modifié entre-temps. Vos réglages sont toujours là : vérifiez-les puis enregistrez à nouveau.'
    emit('reload')
    return
  }
  error.value = cause instanceof Error ? cause.message : fallback
}

async function save() {
  if (saving.value) return
  saving.value = true
  error.value = ''
  const { listId, open, closed, rules } = draft.value
  try {
    emit(
      'saved',
      await api.saveGitHubConnectorListMappings(props.connectorId, {
        version: props.version,
        repository: repository.value,
        mappings: { [repository.value]: listId },
        statusMappings: listId ? { [repository.value]: { open, closed } } : {},
        workflowRules: listId ? { [repository.value]: rules } : {},
      }),
    )
  } catch (cause) {
    fail(cause, 'Enregistrement impossible.')
  } finally {
    saving.value = false
  }
}

function beginCreate() {
  creating.value = true
  newListName.value = repository.value.split('/')[1] ?? repository.value
}

async function createList() {
  if (saving.value) return
  const name = newListName.value.trim()
  if (!name) {
    error.value = 'Donnez un nom à la nouvelle liste.'
    return
  }
  saving.value = true
  error.value = ''
  try {
    await api.createGitHubMappedList(props.connectorId, {
      version: props.version,
      repository: repository.value,
      name,
    })
    creating.value = false
    created = true
    emit('list-created')
  } catch (cause) {
    fail(cause, 'Création de la liste impossible.')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <Modal
    open
    placement="right"
    :title="repository"
    description="Liste reliée et automatismes de ce dépôt."
    :persistent="dirty"
    @close="emit('close')"
  >
    <form class="grid gap-6" @submit.prevent="save">
      <section class="grid gap-2">
        <h3 class="ds-body-sm-strong">Liste reliée</h3>
        <div class="flex flex-wrap gap-2">
          <SelectField
            :model-value="draft.listId"
            :options="listOptions"
            :disabled="saving"
            placeholder="Liste indisponible"
            class="min-w-0 flex-1 basis-56"
            :aria-label="`Liste Girdra pour ${repository}`"
            @update:model-value="changeList"
          />
          <Button v-if="!creating" variant="outline" :disabled="saving" @click="beginCreate">
            Créer une liste
          </Button>
        </div>
        <div v-if="creating" class="flex flex-wrap gap-2">
          <Input
            v-model="newListName"
            class="min-w-0 flex-1 basis-56"
            :aria-label="`Nom de la liste pour ${repository}`"
            placeholder="Nom de la nouvelle liste"
            @keydown.enter.prevent="createList"
          />
          <Button :disabled="saving" @click="createList">
            {{ saving ? 'Création…' : 'Créer et relier' }}
          </Button>
          <Button variant="ghost" @click="creating = false">Annuler</Button>
        </div>
        <p
          v-if="mapping.listId && (listChanged || creating)"
          class="ds-body-sm text-fg-warning"
          role="status"
        >
          {{
            draft.listId || creating
              ? 'Avec une autre liste, les statuts et les règles de ce dépôt sont à refaire.'
              : 'Sans liste, les automatismes de ce dépôt s’arrêtent et ses règles sont effacées. Les cartes existantes restent.'
          }}
        </p>
        <p v-else-if="!draft.listId" class="ds-body-sm text-fg-secondary">
          Choisissez la liste qui recevra les issues de ce dépôt sous forme de cartes.
        </p>
      </section>

      <template v-if="list">
        <section class="grid gap-2">
          <h3 class="ds-body-sm-strong">Issues</h3>
          <div class="grid gap-3 sm:grid-cols-2">
            <div class="ds-body-sm grid gap-1">
              Issue ouverte
              <SelectField
                v-model="draft.open"
                :options="statusOptions"
                :disabled="saving"
                placeholder="Choisir un statut"
                :aria-label="`Statut Girdra lorsque l’issue est ouverte pour ${repository}`"
              />
            </div>
            <div class="ds-body-sm grid gap-1">
              Issue fermée
              <SelectField
                v-model="draft.closed"
                :options="statusOptions"
                :disabled="saving"
                placeholder="Choisir un statut"
                :aria-label="`Statut Girdra lorsque l’issue est fermée pour ${repository}`"
              />
            </div>
          </div>
        </section>

        <section class="grid gap-3">
          <div>
            <h3 class="ds-body-sm-strong">Après un workflow GitHub Actions</h3>
            <p class="ds-body-sm text-fg-secondary">
              Une règle fait avancer les cartes quand un workflow réussit. Elle remplace la clôture
              par « Closes » à la fusion pour les cartes de cette liste. La première règle qui
              correspond s’applique.
            </p>
          </div>
          <fieldset
            v-for="(rule, index) in draft.rules"
            :key="index"
            class="grid min-w-0 gap-4 rounded-lg border border-line-subtle p-3"
            :disabled="saving"
          >
            <legend class="sr-only">Règle {{ index + 1 }}</legend>
            <div class="grid gap-2">
              <div class="flex flex-wrap items-center justify-end gap-1">
                <StatusPill
                  v-if="rule.paused"
                  class="mr-auto"
                  label="En pause"
                  kind="later"
                  tone="slate"
                />
                <Button
                  size="sm"
                  variant="ghost"
                  :aria-label="`${rule.paused ? 'Reprendre' : 'Mettre en pause'} la règle ${index + 1} pour ${repository}`"
                  @click="togglePause(rule)"
                >
                  {{ rule.paused ? 'Reprendre' : 'Mettre en pause' }}
                </Button>
                <Button
                  size="sm"
                  variant="ghost"
                  :aria-label="`Supprimer la règle ${index + 1} pour ${repository}`"
                  @click="draft.rules.splice(index, 1)"
                >
                  Supprimer
                </Button>
              </div>
              <p class="ds-body-sm min-w-0 break-words">
                {{ describeWorkflowRule(rule, list, mapping.workflows) }}
              </p>
              <p v-if="rule.paused" class="ds-caption text-fg-secondary">
                Cette règle ne déplace plus aucune carte. La clôture par «&nbsp;Closes&nbsp;» ne la
                remplace pas.
              </p>
            </div>
            <div role="group" :aria-label="`Workflows de la règle ${index + 1}`">
              <p class="ds-caption text-fg-secondary">Workflows, tous réussis sur le même commit</p>
              <div class="flex flex-wrap gap-x-5 pointer-coarse:mt-1 pointer-coarse:gap-y-2">
                <label
                  v-for="workflow in workflowChoices(rule)"
                  :key="workflow.id"
                  class="ds-body-sm flex min-h-9 items-center gap-2"
                >
                  <Checkbox
                    :model-value="rule.workflowIds.includes(workflow.id)"
                    :disabled="saving"
                    :aria-label="workflow.name"
                    @update:model-value="
                      rule.workflowIds = toggled(rule.workflowIds, workflow.id, $event === true)
                    "
                  />
                  <span class="min-w-0 break-words">{{ workflow.name }}</span>
                </label>
              </div>
            </div>
            <label class="ds-caption grid gap-1 text-fg-secondary">
              Branche (facultative)
              <Input v-model="rule.branch" class="text-foreground" placeholder="main" />
            </label>
            <div role="group" :aria-label="`Statuts de départ de la règle ${index + 1}`">
              <p class="ds-caption text-fg-secondary">Statuts de départ</p>
              <div class="flex flex-wrap gap-x-5 pointer-coarse:mt-1 pointer-coarse:gap-y-2">
                <label
                  v-for="status in sourceChoices(rule)"
                  :key="status.id"
                  class="ds-body-sm flex min-h-9 items-center gap-2"
                >
                  <Checkbox
                    :model-value="rule.sourceStatusIds.includes(status.id)"
                    :disabled="saving"
                    :aria-label="status.name"
                    @update:model-value="
                      rule.sourceStatusIds = toggled(
                        rule.sourceStatusIds,
                        status.id,
                        $event === true,
                      )
                    "
                  />
                  <span class="min-w-0 break-words">{{ status.name }}</span>
                </label>
              </div>
            </div>
            <div class="ds-caption grid gap-1 text-fg-secondary">
              Statut d’arrivée
              <SelectField
                v-model="rule.targetStatusId"
                :options="statusOptions"
                :disabled="saving"
                placeholder="Choisir un statut"
                class="text-foreground"
                :aria-label="`Statut cible de la règle ${index + 1} pour ${repository}`"
              />
            </div>
          </fieldset>
          <Button
            v-if="activeWorkflows.length"
            variant="outline"
            size="sm"
            class="justify-self-start"
            :disabled="saving"
            @click="addRule"
          >
            Ajouter une règle
          </Button>
          <p v-else class="ds-body-sm text-fg-secondary">
            Aucun workflow actif connu pour ce dépôt. Ils apparaissent ici après la prochaine
            synchronisation automatique d’un dépôt relié.
          </p>
        </section>
      </template>

      <div
        class="sticky -bottom-4 -mx-4 -mb-4 grid gap-2 border-t bg-background p-4 sm:-bottom-5 sm:-mx-5 sm:-mb-5 sm:px-5"
      >
        <p v-if="error" class="ds-body-sm text-fg-danger" role="alert">{{ error }}</p>
        <div class="flex justify-end gap-2">
          <Button variant="ghost" @click="emit('close')">Annuler</Button>
          <Button type="submit" :disabled="saving || !dirty">
            {{ saving ? 'Enregistrement…' : 'Enregistrer' }}
          </Button>
        </div>
      </div>
    </form>
  </Modal>
</template>
